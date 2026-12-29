package clipboxes

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/procattr"
)

// maxWide is the width of the copy at most: it is for sharing, the clip
// itself keeps every pixel.
const maxWide = 1920

// Renderer makes the copies with the ffmpeg that ships with VNVR.
type Renderer struct {
	ffmpeg   string
	encoder  []string // nil: this system has no H.264 encoder we ship
	hardware string
}

// NewRenderer uses the ffmpeg at path ("" turns it off).
func NewRenderer(path string) *Renderer {
	r := &Renderer{ffmpeg: path}
	switch runtime.GOOS {
	case "darwin":
		r.encoder, r.hardware = []string{"-c:v", "h264_videotoolbox", "-allow_sw", "1"}, "videotoolbox"
	case "windows":
		r.encoder, r.hardware = []string{"-c:v", "h264_mf"}, "d3d11va"
	}
	return r
}

// Available reports whether copies can be made on this computer.
func (r *Renderer) Available() bool { return r != nil && r.ffmpeg != "" && r.encoder != nil }

// Job is one copy to make.
type Job struct {
	In, Out string
	// Length of the clip, for the progress only.
	Length   time.Duration
	Look     Look
	Samples  []Sample
	Progress func(float64)
}

type video struct {
	w, h int
	fps  float64
}

// Render writes the copy to j.Out. A copy that fails or is stopped leaves no file.
func (r *Renderer) Render(ctx context.Context, j Job) error {
	if !r.Available() {
		return errors.New("clipboxes: not possible on this computer")
	}
	v, err := r.probe(ctx, j.In)
	if err != nil {
		return err
	}
	part := strings.TrimSuffix(j.Out, ".mp4") + ".part"
	defer os.Remove(part)
	// The graphics hardware decodes if it can, else the processor; a sound
	// MP4 does not take is left out.
	for _, try := range []struct {
		hw    string
		sound bool
	}{{r.hardware, true}, {"", true}, {"", false}} {
		if err = r.once(ctx, j, v, part, try.hw, try.sound); err == nil {
			return os.Rename(part, j.Out)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return err
}

func (r *Renderer) command(ctx context.Context, args ...string) (*exec.Cmd, *tail) {
	cmd := exec.CommandContext(ctx, r.ffmpeg, append([]string{"-hide_banner", "-loglevel", "error"}, args...)...)
	procattr.Hide(cmd)
	t := &tail{}
	cmd.Stderr = t
	return cmd, t
}

func (r *Renderer) once(ctx context.Context, j Job, v video, out, hw string, sound bool) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// -copyts and start_time=0: picture n is at n/fps of the clip's own time,
	// the time the samples are in.
	in := []string{"-nostdin", "-copyts"}
	if hw != "" {
		in = append(in, "-hwaccel", hw)
	}
	rate := strconv.FormatFloat(v.fps, 'f', 3, 64)
	size := fmt.Sprintf("%dx%d", v.w, v.h)
	dec, decErr := r.command(ctx, append(in, "-i", "file:"+j.In, "-map", "0:v:0", "-an",
		"-vf", fmt.Sprintf("fps=%s:start_time=0,scale=%d:%d:out_range=tv,format=nv12", rate, v.w, v.h),
		"-c:v", "rawvideo", "-f", "rawvideo", "pipe:1")...)
	pictures, err := dec.StdoutPipe()
	if err != nil {
		return err
	}

	args := []string{"-copyts", "-f", "rawvideo", "-pix_fmt", "nv12", "-s", size, "-r", rate, "-i", "pipe:0"}
	if sound {
		args = append(args, "-i", "file:"+j.In)
	}
	args = append(args, "-map", "0:v:0")
	if sound {
		args = append(args, "-map", "1:a:0?", "-c:a", "copy")
	}
	args = append(args, r.encoder...)
	bits := min(max(int(float64(v.w*v.h)*v.fps*0.13), 1_500_000), 10_000_000)
	args = append(args, "-b:v", strconv.Itoa(bits), "-g", strconv.Itoa(int(v.fps*2)), "-movflags", "+faststart", "-f", "mp4", "-y", "file:"+out)
	enc, encErr := r.command(ctx, args...)
	drawn, err := enc.StdinPipe()
	if err != nil {
		return err
	}
	if err := dec.Start(); err != nil {
		return fmt.Errorf("clipboxes: start ffmpeg: %w", err)
	}
	if err := enc.Start(); err != nil {
		cancel()
		_ = dec.Wait()
		return fmt.Errorf("clipboxes: start ffmpeg: %w", err)
	}

	p := newPainter(v.w, v.h, j.Look)
	buf := make([]byte, v.w*v.h*3/2)
	from := bufio.NewReaderSize(pictures, 1<<20)
	n := 0
	var copyErr error
	for ; ; n++ {
		if _, err := io.ReadFull(from, buf); err != nil {
			break // the end; the decoder says whether it was a good one
		}
		at := time.Duration(float64(n) / v.fps * float64(time.Second))
		p.paint(buf, j.Samples, at)
		if _, copyErr = drawn.Write(buf); copyErr != nil {
			cancel()
			break
		}
		if j.Progress != nil && j.Length > 0 {
			j.Progress(min(1, float64(at)/float64(j.Length)))
		}
	}
	_ = drawn.Close()
	dErr, eErr := dec.Wait(), enc.Wait()
	switch {
	case copyErr != nil || eErr != nil:
		return fmt.Errorf("clipboxes: the copy could not be written: %v %s", errors.Join(copyErr, eErr), encErr.last())
	case n == 0 || dErr != nil:
		return fmt.Errorf("clipboxes: the clip could not be read: %v %s", dErr, decErr.last())
	}
	return nil
}

var (
	sizeRE = regexp.MustCompile(`Stream #\d+:\d+[^\n]*?: Video: [^\n]*?, (\d{2,5})x(\d{2,5})`)
	darRE  = regexp.MustCompile(`Video: [^\n]*DAR (\d+):(\d+)`)
	fpsRE  = regexp.MustCompile(`Video: [^\n]*?, (\d+(?:\.\d+)?) fps`)
)

func (r *Renderer) probe(ctx context.Context, file string) (video, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, r.ffmpeg, "-hide_banner", "-nostdin", "-i", "file:"+file)
	procattr.Hide(cmd)
	var said bytes.Buffer
	cmd.Stderr = &said
	_ = cmd.Run() // always "an output file must be specified"
	v, ok := parseVideo(said.String())
	if !ok {
		return v, errors.New("clipboxes: the clip could not be read")
	}
	return v, nil
}

// parseVideo reads ffmpeg's description; the size is that of the copy, with
// square pixels.
func parseVideo(s string) (video, bool) {
	m := sizeRE.FindStringSubmatch(s)
	if m == nil {
		return video{}, false
	}
	w, _ := strconv.ParseFloat(m[1], 64)
	h, _ := strconv.ParseFloat(m[2], 64)
	if d := darRE.FindStringSubmatch(s); d != nil {
		a, _ := strconv.ParseFloat(d[1], 64)
		b, _ := strconv.ParseFloat(d[2], 64)
		if a > 0 && b > 0 {
			w = h * a / b
		}
	}
	if w < 16 || h < 16 {
		return video{}, false
	}
	if w > maxWide {
		w, h = maxWide, h*maxWide/w
	}
	v := video{w: int(w/2+0.5) * 2, h: int(h/2+0.5) * 2, fps: 25}
	if f := fpsRE.FindStringSubmatch(s); f != nil {
		if n, _ := strconv.ParseFloat(f[1], 64); n > 0 {
			v.fps = min(max(n, 5), 30)
		}
	}
	return v, true
}

// tail keeps the end of what ffmpeg says.
type tail struct{ b []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if len(t.b) > 4096 {
		t.b = append([]byte(nil), t.b[len(t.b)-4096:]...)
	}
	return len(p), nil
}

func (t *tail) last() string {
	s := strings.TrimSpace(string(t.b))
	return s[strings.LastIndexByte(s, '\n')+1:]
}
