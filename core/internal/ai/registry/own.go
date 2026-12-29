package registry

import (
	"archive/zip"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// A user's own model is one ONNX file. Draft keeps a copy of it and says what
// the file tells about itself; the user fills in the rest, tries it on a
// picture (TryOwn), and AddOwn makes a normal pack of it.

const (
	draftPrefix  = ".draft-"
	draftModel   = "model.onnx"
	draftPicture = "picture.jpg"
	// maxPicture bounds the picture a model is tried on.
	maxPicture = 12 << 20
)

var draftRe = regexp.MustCompile(`^[a-zA-Z0-9]{1,32}$`)

var errNoDraft = problem("This file is no longer open here. Choose it again.")

// Draft is an ONNX file being added.
type Draft struct {
	ID, File string
	Bytes    int64
	// Name is suggested from the file's name; "" when that says nothing.
	Name string
	// Formats are the ones the output can be, the likeliest first; Counts is
	// how many classes each would have, 0 when the file does not say.
	Formats []string
	Counts  map[string]int
	// Width and Height are 0 when the file does not say. Fixed: the model
	// takes no other size.
	Width, Height int
	Fixed         bool
	// Labels are the class names, when they are in the file.
	Labels []string
}

// Own is what the user says about a draft.
type Own struct {
	Draft, Name, Format string
	Width, Height       int
	Labels              []string
	// Detect are the labels to report; empty: all.
	Detect    []string
	Color     string
	Letterbox string
	Scale     int
	Threshold float64
}

// IsModelFile reports whether a file or address names an ONNX file rather
// than a pack.
func IsModelFile(file, link string) bool {
	if link != "" {
		u, err := url.Parse(strings.TrimSpace(link))
		return err == nil && strings.EqualFold(path.Ext(u.Path), ".onnx")
	}
	return strings.EqualFold(filepath.Ext(strings.TrimSpace(file)), ".onnx")
}

// OpenDraft copies or downloads an ONNX file and reads what it says. The
// draft before it is dropped.
func (r *Registry) OpenDraft(ctx context.Context, file, link string) (Draft, error) {
	file, link = strings.TrimSpace(file), strings.TrimSpace(link)
	if !IsModelFile(file, link) || (file != "" && link != "") {
		return Draft{}, problem("Choose an .onnx file.")
	}
	r.DropDrafts()
	if err := os.MkdirAll(r.Dir, 0o700); err != nil {
		return Draft{}, err
	}
	dir, err := os.MkdirTemp(r.Dir, draftPrefix)
	if err != nil {
		return Draft{}, err
	}
	d, err := r.fillDraft(ctx, dir, file, link)
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		_ = os.RemoveAll(dir)
		return Draft{}, err
	}
	return d, nil
}

func (r *Registry) fillDraft(ctx context.Context, dir, file, link string) (Draft, error) {
	d := Draft{ID: strings.TrimPrefix(filepath.Base(dir), draftPrefix)}
	dst := filepath.Join(dir, draftModel)
	if link != "" {
		if err := r.download(ctx, link, dst); err != nil {
			return d, err
		}
		u, _ := url.Parse(link)
		d.File = path.Base(u.Path)
	} else {
		fi, err := os.Stat(file)
		if !filepath.IsAbs(file) || err != nil || !fi.Mode().IsRegular() {
			return d, problem("This file does not exist.")
		}
		if fi.Size() > MaxModelBytes {
			return d, problem("The model file is larger than 500 MB.")
		}
		if _, err := copyFile(file, dst, MaxModelBytes); err != nil {
			return d, err
		}
		d.File = filepath.Base(file)
	}
	fi, err := os.Stat(dst)
	if err != nil {
		return d, err
	}
	if fi.Size() > MaxModelBytes {
		return d, problem("The model file is larger than 500 MB.")
	}
	d.Bytes = fi.Size()
	info, err := readONNX(dst)
	if err != nil {
		return d, problem("This is not an ONNX file VNVR can read.")
	}
	d.Name = suggestName(d.File)
	return d, d.read(info)
}

// DropDrafts deletes files that were chosen and not added.
func (r *Registry) DropDrafts() {
	old, _ := filepath.Glob(filepath.Join(r.Dir, draftPrefix+"*"))
	for _, d := range old {
		_ = os.RemoveAll(d)
	}
}

// DropDraft deletes one draft.
func (r *Registry) DropDraft(id string) {
	if dir, err := r.draftDir(id); err == nil {
		_ = os.RemoveAll(dir)
	}
}

func (r *Registry) draftDir(id string) (string, error) {
	if !draftRe.MatchString(id) {
		return "", errNoDraft
	}
	dir := filepath.Join(r.Dir, draftPrefix+id)
	if fi, err := os.Stat(filepath.Join(dir, draftModel)); err != nil || !fi.Mode().IsRegular() {
		return "", errNoDraft
	}
	return dir, nil
}

// suggestName makes a name of a file's; training tools call every file "best".
func suggestName(file string) string {
	n := strings.TrimSpace(strings.TrimSuffix(file, filepath.Ext(file)))
	n = strings.Join(strings.FieldsFunc(n, func(c rune) bool { return c == '_' || c == ' ' }), " ")
	switch strings.ToLower(n) {
	case "best", "last", "model", "weights", "export", "output":
		return ""
	}
	for len(n) > 64 {
		_, k := utf8.DecodeLastRuneInString(n)
		n = n[:len(n)-k]
	}
	return n
}

// read fills in what the file says, and refuses a model VNVR cannot use.
func (d *Draft) read(info onnxInfo) error {
	switch task := info.Meta["task"]; task {
	case "", "detect":
	default:
		return problem("This model is made for “{task}”. VNVR uses models that find objects (task “detect”).", "task", truncated(task))
	}
	in := -1
	for i, v := range info.Inputs { // old files list their weights too
		if len(v.Dims) == 4 && (v.Dims[1] == 3 || v.Dims[1] == -1) {
			in = i
			break
		}
	}
	if in < 0 {
		return problem("This model does not take a colour picture in the usual layout (1, 3, height, width).")
	}
	v := info.Inputs[in]
	if v.Type != 0 && v.Type != onnxFloat {
		return problem("This model takes numbers VNVR does not use. Export it again as float32, without half precision or int8.")
	}
	if v.Dims[0] > 1 {
		return problem("This model takes {count} pictures at a time. Export it again with batch size 1.", "count", strconv.FormatInt(v.Dims[0], 10))
	}
	h, w := int(v.Dims[2]), int(v.Dims[3])
	d.Fixed = h > 0 && w > 0
	if !d.Fixed {
		h, w = metaSize(info.Meta["imgsz"])
	}
	if h > 0 || w > 0 {
		if !sideOK(h) || !sideOK(w) {
			return problem("This model takes pictures of {width} × {height}. VNVR needs 32 to 1280, divisible by 32.", "width", strconv.Itoa(w), "height", strconv.Itoa(h))
		}
		d.Width, d.Height = w, h
	}
	out := info.Outputs[0].Dims
	if len(out) != 0 && (len(out) != 3 || out[0] > 1) {
		return problem("VNVR cannot read this model’s answer. It reads YOLOX, YOLOv5, YOLOv8 and YOLO11 models that find objects.")
	}
	a, b := int64(-1), int64(-1)
	if len(out) == 3 {
		a, b = out[1], out[2]
	}
	cells := int64(0)
	for _, st := range []int{8, 16, 32} {
		cells += int64((d.Width / st) * (d.Height / st))
	}
	if b == 6 && a > 0 && a <= 1000 && a != cells && a != 3*cells {
		return problem("This model already filters its own results (end-to-end, or with NMS). Export it again without that.")
	}
	d.Formats, d.Counts = formats(a, b, cells, info.Meta)
	if len(d.Formats) == 0 {
		return problem("VNVR cannot read this model’s answer. It reads YOLOX, YOLOv5, YOLOv8 and YOLO11 models that find objects.")
	}
	d.Labels = pyNames(info.Meta["names"])
	if n := d.Counts[d.Formats[0]]; slices.ContainsFunc(d.Labels, badLabel) || (n > 0 && len(d.Labels) > 0 && len(d.Labels) != n) {
		d.Labels = nil
	}
	return nil
}

// formats are the output formats a [1, a, b] output can be, the likeliest
// first; -1 is a side the file does not say, cells the grid of the input.
func formats(a, b, cells int64, meta map[string]string) ([]string, map[string]int) {
	var out []string
	counts := map[string]int{}
	add := func(f string, n int64) {
		if n < 0 || n > maxLabels {
			return
		}
		out = append(out, f)
		counts[f] = int(n)
	}
	wide := a > 0 && b > 0 && a < b // classes first: YOLOv8
	tall := a > 0 && b > 0 && a > b
	switch {
	case wide:
		if a >= 5 {
			add("yolov8", a-4)
		}
	case tall && b >= 6 && a == cells:
		add("yolox", b-5)
		add("yolov5", b-5)
	case tall && b >= 6:
		add("yolov5", b-5)
		if cells == 0 {
			add("yolox", b-5)
		}
	case tall:
	case a >= 5 && b < 0 && a <= maxLabels+4:
		add("yolov8", a-4)
	case b >= 6 && a < 0 && b <= maxLabels+5:
		add("yolov5", b-5)
		add("yolox", b-5)
	case a < 0 && b < 0:
		// Ultralytics says what it exported; its YOLOv5 only names and stride.
		if meta["task"] != "" || meta["names"] == "" {
			add("yolov8", 0)
			add("yolov5", 0)
		} else {
			add("yolov5", 0)
			add("yolov8", 0)
		}
		add("yolox", 0)
	}
	return out, counts
}

// metaSize reads Ultralytics' imgsz, "[640, 640]" (height, width) or "640".
func metaSize(s string) (h, w int) {
	p := strings.Split(strings.Trim(strings.TrimSpace(s), "[]()"), ",")
	h, err := strconv.Atoi(strings.TrimSpace(p[0]))
	if err != nil {
		return 0, 0
	}
	if len(p) == 1 {
		return h, h
	}
	if w, err = strconv.Atoi(strings.TrimSpace(p[1])); err != nil {
		return 0, 0
	}
	return h, w
}

func badLabel(l string) bool { return strings.TrimSpace(l) == "" || len(l) > 64 }

func truncated(s string) string {
	if len(s) > 40 {
		return strings.ToValidUTF8(s[:40], "") + "…"
	}
	return s
}

// ---- class names ----

var classWords = map[string]string{
	"motorbike": "motorcycle", "cell-phone": "phone", "cellphone": "phone", "mobile-phone": "phone", "mobile": "phone", "smartphone": "phone",
	"handbag": "bag", "backpack": "bag", "hardhat": "helmet", "hard-hat": "helmet", "no-hardhat": "no-helmet", "without-helmet": "no-helmet",
	"nguoi": "person", "xe-may": "motorcycle", "o-to": "car", "oto": "car", "xe-dap": "bicycle", "xe-buyt": "bus", "xe-tai": "truck",
	"dien-thoai": "phone", "cho": "dog", "meo": "cat", "lua": "fire", "khoi": "smoke", "mu-bao-hiem": "helmet", "khong-mu-bao-hiem": "no-helmet",
}

// className is the VNVR class of a label: lower-case letters, digits and
// dashes. i numbers a label with none of these.
func className(label string, i int) string {
	var b strings.Builder
	for _, c := range foldVietnamese(strings.ToLower(label)) {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
			b.WriteRune(c)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" {
		return fmt.Sprintf("object-%d", i+1)
	}
	if w := classWords[s]; w != "" {
		return w
	}
	if len(s) > 32 {
		s = strings.Trim(s[:32], "-")
	}
	return s
}

var vietnamese = func() map[rune]rune {
	m := map[rune]rune{'đ': 'd'}
	for to, from := range map[rune]string{
		'a': "àáảãạăằắẳẵặâầấẩẫậ", 'e': "èéẻẽẹêềếểễệ", 'i': "ìíỉĩị",
		'o': "òóỏõọôồốổỗộơờớởỡợ", 'u': "ùúủũụưừứửữự", 'y': "ỳýỷỹỵ",
	} {
		for _, c := range from {
			m[c] = to
		}
	}
	return m
}()

// foldVietnamese takes the marks off lower-case Vietnamese letters, typed as
// one character or with the marks after the letter.
func foldVietnamese(s string) string {
	return strings.Map(func(c rune) rune {
		if to, ok := vietnamese[c]; ok {
			return to
		}
		if c >= 0x300 && c <= 0x36f {
			return -1
		}
		return c
	}, s)
}

// ---- trying and adding ----

// manifest is the description of a draft, checked. Messages are about the
// form, not about a vnvr-model.json the user never wrote.
func (o Own) manifest() (Manifest, error) {
	labels := make([]string, len(o.Labels))
	for i, l := range o.Labels {
		labels[i] = strings.TrimSpace(l)
	}
	o.Labels = labels
	name := strings.TrimSpace(o.Name)
	switch {
	case name == "" || len(name) > 64:
		return Manifest{}, problem("Enter a name (up to 64 characters).")
	case o.Format != "yolox" && o.Format != "yolov5" && o.Format != "yolov8":
		return Manifest{}, problem("Choose the kind of model.")
	case !sideOK(o.Width) || !sideOK(o.Height):
		return Manifest{}, problem("The picture size must be 32 to 1280 and divisible by 32.")
	case len(o.Labels) == 0 || len(o.Labels) > maxLabels || slices.ContainsFunc(o.Labels, badLabel):
		return Manifest{}, problem("Enter the class names, one per line, each up to 64 characters.")
	case o.Threshold != 0 && (o.Threshold < 0.05 || o.Threshold > 0.95):
		return Manifest{}, problem("Minimum confidence must be 0.05 to 0.95.")
	}
	m := Manifest{Schema: 1, ID: "own", Name: name, Version: "1.0.0", File: draftModel, Format: o.Format,
		Input:  Input{Width: o.Width, Height: o.Height, Color: o.Color, Letterbox: o.Letterbox, Scale: o.Scale},
		Labels: o.Labels, Classes: map[string]string{}, Threshold: o.Threshold}
	if o.Format == "yolox" { // as its official export
		m.Input.Color = cmp.Or(m.Input.Color, "bgr")
		m.Input.Letterbox = cmp.Or(m.Input.Letterbox, "topleft")
		m.Input.Scale = cmp.Or(m.Input.Scale, 1)
	}
	for i, l := range o.Labels {
		if len(o.Detect) == 0 || slices.Contains(o.Detect, l) {
			if _, ok := m.Classes[l]; !ok {
				m.Classes[l] = className(l, i)
			}
		}
	}
	if len(m.Classes) == 0 {
		return Manifest{}, problem("Choose at least one thing to detect.")
	}
	if len(m.Classes) > maxClassesInMap {
		return Manifest{}, problem("Choose at most {max} things to detect.", "max", strconv.Itoa(maxClassesInMap))
	}
	return m, m.Validate()
}

// Seen is one object found in a trial; Box is x1, y1, x2, y2 as shares of the
// picture.
type Seen struct {
	Class string     `json:"class"`
	Score float32    `json:"score"`
	Box   [4]float32 `json:"box"`
}

// TryOwn runs a draft on a JPEG picture. Low scores are reported too, so the
// confidence can be chosen by looking.
func (r *Registry) TryOwn(ctx context.Context, o Own, picture []byte) (CheckResult, error) {
	dir, err := r.draftDir(o.Draft)
	if err != nil {
		return CheckResult{}, err
	}
	if strings.TrimSpace(o.Name) == "" {
		o.Name = "model" // it can be named after the trial
	}
	m, err := o.manifest()
	if err != nil {
		return CheckResult{}, err
	}
	if len(picture) == 0 || len(picture) > maxPicture {
		return CheckResult{}, problem("This picture cannot be read. Choose a JPEG or PNG picture.")
	}
	if r.Check == nil {
		return CheckResult{}, ErrUnavailable
	}
	// Each trial has a folder of its own beside the model, so two never mix.
	try, err := os.MkdirTemp(dir, "try-")
	if err != nil {
		return CheckResult{}, err
	}
	defer os.RemoveAll(try)
	if err := os.Link(filepath.Join(dir, draftModel), filepath.Join(try, draftModel)); err != nil {
		if _, err := copyFile(filepath.Join(dir, draftModel), filepath.Join(try, draftModel), MaxModelBytes); err != nil {
			return CheckResult{}, err
		}
	}
	b, _ := json.Marshal(m)
	if err := os.WriteFile(filepath.Join(try, manifestName), b, 0o600); err != nil {
		return CheckResult{}, err
	}
	if err := os.WriteFile(filepath.Join(try, draftPicture), picture, 0o600); err != nil {
		return CheckResult{}, err
	}
	cctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	res, err := r.Check(cctx, "-try-pack", try)
	if err != nil {
		return res, err
	}
	if !res.OK {
		return res, problem("The model did not run: {error}", "error", res.Error)
	}
	return res, nil
}

// AddOwn keeps a draft as a pack.
func (r *Registry) AddOwn(ctx context.Context, o Own) (Detector, error) {
	dir, err := r.draftDir(o.Draft)
	if err != nil {
		return Detector{}, err
	}
	m, err := o.manifest()
	if err != nil {
		return Detector{}, err
	}
	base := slug(foldVietnamese(strings.ToLower(m.Name)))
	if base == "plugin" {
		base = "model"
	}
	m.ID = base
	for i := 2; ; i++ {
		if _, err := r.find(ctx, m.ID); errors.Is(err, ErrNotFound) {
			break
		} else if err != nil {
			return Detector{}, err
		}
		m.ID = fmt.Sprintf("%s-%d", base, i)
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, manifestName), b, 0o600); err != nil {
		return Detector{}, err
	}
	d, err := r.addPack(ctx, dir, false, nil)
	if err == nil {
		_ = os.RemoveAll(dir)
	}
	return d, err
}

// Export writes a model the user added as a pack, <id>-<version>.zip in
// folder, and returns its path. A file already there is kept.
func (r *Registry) Export(ctx context.Context, id, folder string) (string, error) {
	d, err := r.find(ctx, id)
	if err != nil {
		return "", err
	}
	if d.Kind != KindPack {
		return "", problem("Only a model added to this computer can be saved as a pack.")
	}
	if fi, err := os.Stat(folder); !filepath.IsAbs(folder) || err != nil || !fi.IsDir() {
		return "", problem("This folder does not exist.")
	}
	dir := filepath.Join(r.packsDir(), id)
	m, err := readManifest(dir)
	if err != nil {
		return "", err
	}
	base := id
	if v := className(m.Version, 0); m.Version != "" && !strings.HasPrefix(v, "object-") {
		base += "-" + strings.ReplaceAll(v, "-", ".")
	}
	tmp, err := os.CreateTemp(folder, ".vnvr-*.zip")
	if err != nil {
		return "", problem("VNVR cannot write to this folder: {error}", "error", trimErr(withoutPath(err)))
	}
	defer os.Remove(tmp.Name())
	z := zip.NewWriter(tmp)
	for _, f := range []string{manifestName, m.File} {
		if err = zipIn(ctx, z, filepath.Join(dir, f), f); err != nil {
			break
		}
	}
	if err == nil {
		err = z.Close()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", problem("VNVR cannot write to this folder: {error}", "error", trimErr(withoutPath(err)))
	}
	for i := 1; ; i++ {
		name := base + ".zip"
		if i > 1 {
			name = fmt.Sprintf("%s (%d).zip", base, i)
		}
		dst := filepath.Join(folder, name)
		if _, err := os.Lstat(dst); err == nil {
			continue
		}
		if err := os.Rename(tmp.Name(), dst); err != nil {
			return "", problem("VNVR cannot write to this folder: {error}", "error", trimErr(withoutPath(err)))
		}
		return dst, nil
	}
}

func zipIn(ctx context.Context, z *zip.Writer, src, name string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store}) // weights do not get smaller
	if err != nil {
		return err
	}
	buf := make([]byte, 1<<20)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := in.Read(buf)
		if _, werr := w.Write(buf[:n]); werr != nil {
			return werr
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// withoutPath leaves the file's name out of an error.
func withoutPath(err error) error {
	var pe *os.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	var le *os.LinkError
	if errors.As(err, &le) {
		return le.Err
	}
	return err
}
