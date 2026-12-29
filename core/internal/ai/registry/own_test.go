package registry

import (
	"archive/zip"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/vision"
)

func pbBytes(field int, b []byte) []byte {
	out := binary.AppendUvarint(nil, uint64(field)<<3|2)
	return append(binary.AppendUvarint(out, uint64(len(b))), b...)
}

func pbInt(field int, v uint64) []byte {
	return binary.AppendUvarint(binary.AppendUvarint(nil, uint64(field)<<3), v)
}

func tensor(name string, typ uint64, dims ...int64) []byte {
	var shape []byte
	for _, d := range dims {
		one := pbInt(1, uint64(d))
		if d < 0 {
			one = pbBytes(2, []byte("batch"))
		}
		shape = append(shape, pbBytes(1, one)...)
	}
	t := append(pbInt(1, typ), pbBytes(2, shape)...)
	return append(pbBytes(1, []byte(name)), pbBytes(2, pbBytes(1, t))...)
}

// onnxFile builds the description part of an ONNX file, with some weights.
func onnxFile(in, out []byte, meta map[string]string) []byte {
	graph := pbBytes(5, make([]byte, 1000)) // initializer
	graph = append(graph, pbBytes(11, in)...)
	graph = append(graph, pbBytes(12, out)...)
	b := append(pbInt(1, 8), pbBytes(7, graph)...)
	for k, v := range meta {
		b = append(b, pbBytes(14, append(pbBytes(1, []byte(k)), pbBytes(2, []byte(v))...))...)
	}
	return b
}

func TestOpenDraft(t *testing.T) {
	pic := func(h, w int64) []byte { return tensor("images", 1, 1, 3, h, w) }
	two := "{0: 'helmet', 1: \"driver's bag\"}"
	for name, c := range map[string]struct {
		file    []byte
		formats []string
		w, h    int
		fixed   bool
		labels  []string
		want    string
	}{
		"yolov8":        {file: onnxFile(pic(640, 640), tensor("o", 1, 1, 6, 8400), map[string]string{"task": "detect", "names": two}), formats: []string{"yolov8"}, w: 640, h: 640, fixed: true, labels: []string{"helmet", "driver's bag"}},
		"yolov8 any":    {file: onnxFile(tensor("i", 1, -1, 3, -1, -1), tensor("o", 1, -1, -1, -1), map[string]string{"task": "detect", "names": two, "imgsz": "[384, 640]"}), formats: []string{"yolov8", "yolov5", "yolox"}, w: 640, h: 384, labels: []string{"helmet", "driver's bag"}},
		"yolov5":        {file: onnxFile(pic(640, 640), tensor("o", 1, 1, 25200, 7), map[string]string{"names": "['a', 'b']", "stride": "32"}), formats: []string{"yolov5"}, w: 640, h: 640, fixed: true, labels: []string{"a", "b"}},
		"yolox":         {file: onnxFile(pic(416, 416), tensor("o", 1, 1, 3549, 85), nil), formats: []string{"yolox", "yolov5"}, w: 416, h: 416, fixed: true},
		"one class":     {file: onnxFile(pic(640, 640), tensor("o", 1, 1, 5, 8400), nil), formats: []string{"yolov8"}, w: 640, h: 640, fixed: true},
		"yolox 1 class": {file: onnxFile(pic(416, 416), tensor("o", 1, 1, 3549, 6), nil), formats: []string{"yolox", "yolov5"}, w: 416, h: 416, fixed: true},
		"wrong names":   {file: onnxFile(pic(640, 640), tensor("o", 1, 1, 7, 8400), map[string]string{"names": two}), formats: []string{"yolov8"}, w: 640, h: 640, fixed: true},
		"segment":       {file: onnxFile(pic(640, 640), tensor("o", 1, 1, 116, 8400), map[string]string{"task": "segment"}), want: "This model is made for “{task}”."},
		"end to end":    {file: onnxFile(pic(640, 640), tensor("o", 1, 1, 300, 6), nil), want: "This model already filters its own results"},
		"classifier":    {file: onnxFile(pic(224, 224), tensor("o", 1, 1, 1000), nil), want: "VNVR cannot read this model’s answer."},
		"half":          {file: onnxFile(tensor("i", 10, 1, 3, 640, 640), tensor("o", 10, 1, 6, 8400), nil), want: "This model takes numbers VNVR does not use."},
		"batch":         {file: onnxFile(tensor("i", 1, 8, 3, 640, 640), tensor("o", 1, 8, 6, 8400), nil), want: "This model takes {count} pictures at a time."},
		"size":          {file: onnxFile(pic(1536, 1536), tensor("o", 1, 1, 6, 48384), nil), want: "This model takes pictures of {width} × {height}."},
		"no picture":    {file: onnxFile(tensor("i", 1, 1, 80, 3000), tensor("o", 1, 1, 6, 8400), nil), want: "This model does not take a colour picture"},
		"not onnx":      {file: []byte("PK\x03\x04 pytorch"), want: "This is not an ONNX file VNVR can read."},
		"cut short":     {file: onnxFile(pic(640, 640), tensor("o", 1, 1, 6, 8400), nil)[:600], want: "This is not an ONNX file VNVR can read."},
		"empty":         {file: nil, want: "This is not an ONNX file VNVR can read."},
	} {
		t.Run(name, func(t *testing.T) {
			var calls []string
			r := newReg(t, okCheck(&calls))
			p := filepath.Join(t.TempDir(), "helmet_v2.ONNX")
			if err := os.WriteFile(p, c.file, 0o600); err != nil {
				t.Fatal(err)
			}
			d, err := r.OpenDraft(context.Background(), p, "")
			if c.want != "" {
				if err == nil || !strings.HasPrefix(err.Error(), c.want) {
					t.Fatalf("%v", err)
				}
				if left, _ := filepath.Glob(filepath.Join(r.Dir, ".draft-*")); len(left) != 0 {
					t.Error("left behind", left)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(d.Formats, c.formats) || d.Width != c.w || d.Height != c.h || d.Fixed != c.fixed || !slices.Equal(d.Labels, c.labels) || d.Name != "helmet v2" || d.Bytes != int64(len(c.file)) {
				t.Errorf("%+v", d)
			}
		})
	}
}

func TestPyNames(t *testing.T) {
	for in, want := range map[string][]string{
		`{0: 'a', 1: 'b'}`: {"a", "b"}, `{1: 'b', 0: 'a'}`: {"a", "b"}, `['x, y', "z"]`: {"x, y", "z"}, `{0: 'it\'s'}`: {"it's"}, `{"0": "a"}`: {"a"},
		`{0: 'a', 2: 'b'}`: nil, `{0: 'a`: nil, `{0: a}`: nil, ``: nil, `x`: nil, `{99999999: 'a'}`: nil, `{'a': 'b'}`: nil,
	} {
		if got := pyNames(in); !slices.Equal(got, want) {
			t.Errorf("%s: %q", in, got)
		}
	}
}

func TestClassName(t *testing.T) {
	for in, want := range map[string]string{
		"Person": "person", "No Hardhat": "no-helmet", "cell phone": "phone", "Người": "person", "Xe máy": "motorcycle", "Đeo khẩu trang": "deo-khau-trang",
		"Xe ma\u0301y": "motorcycle", "ヘルメット": "object-3", "--": "object-3", strings.Repeat("ab ", 30): "ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab",
	} {
		got := className(in, 2)
		if got != want || !vision.ValidClassName(got) {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func ownDraft(t *testing.T, r *Registry) Own {
	t.Helper()
	p := filepath.Join(t.TempDir(), "best.onnx")
	b := onnxFile(tensor("i", 1, 1, 3, 640, 640), tensor("o", 1, 1, 6, 8400), nil)
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := r.OpenDraft(context.Background(), p, "")
	if err != nil {
		t.Fatal(err)
	}
	if d.Name != "" {
		t.Errorf("name %q", d.Name)
	}
	return Own{Draft: d.ID, Name: "Mũ bảo hộ", Format: "yolov8", Width: 640, Height: 640, Labels: []string{" Mũ bảo hiểm ", "Người"}}
}

func TestOwnModel(t *testing.T) {
	ctx := context.Background()
	var calls []string
	ok := okCheck(&calls)
	var tried Manifest
	r := newReg(t, func(ctx context.Context, flag, arg string) (CheckResult, error) {
		if flag == "-try-pack" {
			b, _ := os.ReadFile(filepath.Join(arg, manifestName))
			if err := json.Unmarshal(b, &tried); err != nil {
				return CheckResult{}, err
			}
			if _, err := os.Stat(filepath.Join(arg, "model.onnx")); err != nil {
				return CheckResult{}, err
			}
			if b, _ := os.ReadFile(filepath.Join(arg, "picture.jpg")); string(b) != "jpg" {
				return CheckResult{}, errors.New("no picture")
			}
			return CheckResult{OK: true, Seen: []Seen{{Class: "helmet", Score: 0.4}}}, nil
		}
		return ok(ctx, flag, arg)
	})
	o := ownDraft(t, r)
	noName := o
	noName.Name = ""
	res, err := r.TryOwn(ctx, noName, []byte("jpg"))
	if err != nil || len(res.Seen) != 1 || tried.Classes["Mũ bảo hiểm"] != "helmet" || tried.Classes["Người"] != "person" {
		t.Fatalf("%+v %v %+v", res, err, tried)
	}
	if _, err := r.AddOwn(ctx, noName); err == nil {
		t.Error("added without a name")
	}
	for name, change := range map[string]func(*Own){
		"format": func(o *Own) { o.Format = "ssd" }, "size": func(o *Own) { o.Width = 641 }, "labels": func(o *Own) { o.Labels = nil },
		"empty label": func(o *Own) { o.Labels = []string{"a", " "} }, "threshold": func(o *Own) { o.Threshold = 2 }, "detect": func(o *Own) { o.Detect = []string{"zebra"} },
		"color": func(o *Own) { o.Color = "cmyk" }, "draft": func(o *Own) { o.Draft = "../x" }, "gone": func(o *Own) { o.Draft = "123" },
	} {
		bad := o
		change(&bad)
		if _, err := r.AddOwn(ctx, bad); err == nil {
			t.Error("added with bad", name)
		}
	}
	o.Detect = []string{"Mũ bảo hiểm"}
	d, err := r.AddOwn(ctx, o)
	if err != nil {
		t.Fatal(err)
	}
	if d.ID != "mu-bao-ho" || d.Name != o.Name || !slices.Equal(d.Classes, []string{"helmet"}) || d.License != "" {
		t.Errorf("%+v", d)
	}
	if _, err := r.AddOwn(ctx, o); !errors.Is(err, errNoDraft) && err.Error() != errNoDraft.Error() {
		t.Error("the draft is still there:", err)
	}
	// The same name again is another model.
	o2 := ownDraft(t, r)
	if d, err = r.AddOwn(ctx, o2); err != nil || d.ID != "mu-bao-ho-2" {
		t.Fatalf("%+v %v", d, err)
	}

	// Saved as a pack, it can be added elsewhere.
	out := t.TempDir()
	p, err := r.Export(ctx, "mu-bao-ho", out)
	if err != nil || filepath.Base(p) != "mu-bao-ho-1.0.0.zip" {
		t.Fatal(p, err)
	}
	if p2, err := r.Export(ctx, "mu-bao-ho", out); err != nil || filepath.Base(p2) != "mu-bao-ho-1.0.0 (2).zip" {
		t.Fatal(p2, err)
	}
	z, err := zip.OpenReader(p)
	if err != nil || len(z.File) != 2 {
		t.Fatal(err)
	}
	z.Close()
	other := newReg(t, ok)
	if d, err = other.AddFrom(ctx, p, "", false); err != nil || d.ID != "mu-bao-ho" || !slices.Equal(d.Classes, []string{"helmet"}) {
		t.Fatalf("%+v %v", d, err)
	}
	if left, _ := filepath.Glob(filepath.Join(out, ".*")); len(left) != 0 {
		t.Error(left)
	}
	for _, c := range [][2]string{{BuiltinID, out}, {"none", out}, {"mu-bao-ho", "rel"}, {"mu-bao-ho", filepath.Join(out, "none")}} {
		if _, err := r.Export(ctx, c[0], c[1]); err == nil {
			t.Error("exported", c)
		}
	}
}

// A model that cannot run stays a draft, to be corrected.
func TestOwnRefused(t *testing.T) {
	r := newReg(t, func(context.Context, string, string) (CheckResult, error) {
		return CheckResult{Error: "output has 2 classes"}, nil
	})
	o := ownDraft(t, r)
	if _, err := r.TryOwn(context.Background(), o, []byte("jpg")); err == nil {
		t.Error("tried")
	}
	if _, err := r.AddOwn(context.Background(), o); err == nil {
		t.Error("added")
	}
	if _, err := r.draftDir(o.Draft); err != nil {
		t.Error(err)
	}
	r.DropDraft(o.Draft)
	if _, err := r.draftDir(o.Draft); err == nil {
		t.Error("still there")
	}
}

func FuzzReadONNX(f *testing.F) {
	f.Add(onnxFile(tensor("i", 1, 1, 3, 640, 640), tensor("o", 1, 1, 6, 8400), map[string]string{"names": "{0: 'a', 1: 'b'}"}))
	f.Fuzz(func(t *testing.T, b []byte) {
		p := filepath.Join(t.TempDir(), "a.onnx")
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		if info, err := readONNX(p); err == nil {
			_ = (&Draft{}).read(info)
		}
	})
}
