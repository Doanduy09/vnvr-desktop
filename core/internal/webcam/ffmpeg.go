package webcam

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// ffmpegSource reads cameras with ffmpeg: avfoundation on macOS, dshow on
// Windows.
type ffmpegSource struct {
	bin  string
	goos string
}

func platform(bin string) Source {
	if bin == "" || (runtime.GOOS != "darwin" && runtime.GOOS != "windows") {
		return nil
	}
	return ffmpegSource{bin: bin, goos: runtime.GOOS}
}

// say runs ffmpeg for what it prints; it ends with an error by design.
func (f ffmpegSource) say(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, f.bin, append([]string{"-hide_banner", "-nostdin"}, args...)...)
	hide(cmd)
	b, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if len(b) == 0 && err != nil {
		return "", err
	}
	return string(b), nil
}

func (f ffmpegSource) List(ctx context.Context) ([]Device, error) {
	if f.goos == "windows" {
		out, err := f.say(ctx, "-f", "dshow", "-list_devices", "true", "-i", "dummy")
		return parseDshow(out), err
	}
	out, err := f.say(ctx, "-f", "avfoundation", "-list_devices", "true", "-i", "")
	return parseAVFoundation(out), err
}

func (f ffmpegSource) Modes(ctx context.Context, id string) ([]Mode, error) {
	if f.goos == "windows" {
		out, err := f.say(ctx, "-f", "dshow", "-list_options", "true", "-i", "video="+id)
		return parseDshowModes(out), err
	}
	// Asked for a size no camera has, avfoundation lists those it has.
	out, err := f.say(ctx, "-f", "avfoundation", "-video_device_id", "uid:"+id, "-video_size", "2x2", "-framerate", "1", "-i", "", "-f", "null", "-")
	return parseAVFoundationModes(out), err
}

// args is the whole command line for one camera.
func (f ffmpegSource) args(id string, m *Mode) []string {
	a := []string{"-hide_banner", "-nostdin", "-nostats", "-loglevel", "warning", "-fflags", "nobuffer"}
	if f.goos == "windows" {
		a = append(a, "-f", "dshow", "-rtbufsize", "64M")
	} else {
		a = append(a, "-f", "avfoundation", "-pixel_format", "nv12", "-video_device_id", "uid:"+id)
	}
	if m != nil {
		a = append(a, m.input...)
		a = append(a, "-video_size", fmt.Sprintf("%dx%d", m.Width, m.Height), "-framerate", m.fps)
	} else if f.goos != "windows" {
		a = append(a, "-framerate", "30")
	}
	if f.goos == "windows" {
		a = append(a, "-i", "video="+id)
	} else {
		a = append(a, "-i", "")
	}
	return append(a, f.output(m)...)
}

// output encodes H.264 with a picture that stands on its own every 2 s.
func (f ffmpegSource) output(m *Mode) []string {
	rate := 2_500_000
	a := []string{"-an", "-sn", "-dn"}
	gop := 60
	if m != nil {
		fps := m.FPS
		if fps > 31 {
			fps = 30
			a = append(a, "-r", "30")
		}
		rate = min(max(int(float64(m.Width*m.Height)*fps*0.09), 800_000), 6_000_000)
		gop = max(int(fps*2), 2)
	}
	a = append(a, "-pix_fmt", "nv12")
	if f.goos == "windows" {
		a = append(a, "-c:v", "h264_mf", "-flags", "low_delay")
	} else {
		a = append(a, "-c:v", "h264_videotoolbox", "-realtime", "1", "-allow_sw", "1")
	}
	return append(a, "-b:v", strconv.Itoa(rate), "-g", strconv.Itoa(gop), "-bf", "0",
		"-force_key_frames", "expr:gte(t,n_forced*2)",
		"-f", "mpegts", "-mpegts_flags", "+pat_pmt_at_frames", "-muxdelay", "0", "-muxpreload", "0", "-flush_packets", "1", "pipe:1")
}

func (f ffmpegSource) Run(ctx context.Context, id string, m *Mode, out func([]byte)) error {
	return f.pipe(ctx, f.args(id, m), out)
}

func (f ffmpegSource) pipe(ctx context.Context, args []string, out func([]byte)) error {
	cmd := exec.CommandContext(ctx, f.bin, args...)
	hide(cmd)
	cmd.WaitDelay = 3 * time.Second
	said := &tail{max: 8 << 10}
	cmd.Stderr = said
	p, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	buf := make([]byte, 64<<10)
	for {
		n, err := p.Read(buf)
		if n > 0 {
			out(buf[:n])
		}
		if err != nil {
			if err != io.EOF && ctx.Err() == nil {
				cmd.Process.Kill()
			}
			break
		}
	}
	err = cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return explain(said.String(), err)
}

// explain turns what ffmpeg said into one of the package's errors.
func explain(said string, err error) error {
	s := strings.ToLower(said)
	last := strings.TrimSpace(said)
	if i := strings.LastIndex(last, "\n"); i >= 0 && len(last) > 400 {
		last = last[len(last)-400:]
	}
	why := ErrFailed
	switch {
	case strings.Contains(s, "failed to create av capture input device"), strings.Contains(s, "not authorized"), strings.Contains(s, "access is denied"), strings.Contains(s, "access denied"):
		why = ErrDenied
	case strings.Contains(s, "already in use"), strings.Contains(s, "device or resource busy"), strings.Contains(s, "could not run graph"):
		why = ErrBusy
	case strings.Contains(s, "video device not found"), strings.Contains(s, "could not find video device"):
		why = ErrMissing
	}
	return fmt.Errorf("%w: %v: %s", why, err, last)
}

// tail keeps the end of what is written to it.
type tail struct {
	max int
	b   bytes.Buffer
}

func (t *tail) Write(p []byte) (int, error) {
	t.b.Write(p)
	if n := t.b.Len() - t.max; n > 0 {
		t.b.Next(n)
	}
	return len(p), nil
}
func (t *tail) String() string { return t.b.String() }

var (
	reAVF       = regexp.MustCompile(`\] \[\d+\] (.+?)\s+\[uid:(.+?)\](?:\s+\[serial:.*\])?\s*$`)
	reAVFMode   = regexp.MustCompile(`(\d+)x(\d+)@\[([\d.]+) ([\d.]+)\]fps`)
	reDshow     = regexp.MustCompile(`"(.+)" \(([^)]*)\)\s*$`)
	reDshowAlt  = regexp.MustCompile(`Alternative name "(.+)"`)
	reDshowMode = regexp.MustCompile(`(vcodec|pixel_format)=(\S+)\s+min s=\d+x\d+ fps=[\d.]+ max s=(\d+)x(\d+) fps=([\d.]+)`)
)

func lines(s string) *bufio.Scanner {
	sc := bufio.NewScanner(strings.NewReader(s))
	sc.Buffer(nil, 1<<20)
	return sc
}

// parseAVFoundation reads the video part of the list; screens have no uid.
func parseAVFoundation(out string) []Device {
	var l []Device
	for sc := lines(out); sc.Scan(); {
		if strings.Contains(sc.Text(), "audio devices:") {
			break
		}
		if m := reAVF.FindStringSubmatch(sc.Text()); m != nil {
			l = append(l, Device{ID: m[2], Name: m[1]})
		}
	}
	return l
}

func parseAVFoundationModes(out string) []Mode {
	var l []Mode
	for sc := lines(out); sc.Scan(); {
		m := reAVFMode.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		w, _ := strconv.Atoi(m[1])
		h, _ := strconv.Atoi(m[2])
		// avfoundation takes only the top of a range.
		fps, _ := strconv.ParseFloat(m[4], 64)
		l = append(l, Mode{Width: w, Height: h, FPS: fps, fps: m[4]})
	}
	return l
}

func parseDshow(out string) []Device {
	var l []Device
	name := ""
	for sc := lines(out); sc.Scan(); {
		if m := reDshowAlt.FindStringSubmatch(sc.Text()); m != nil {
			if name != "" {
				l = append(l, Device{ID: m[1], Name: name})
			}
			name = ""
		} else if m := reDshow.FindStringSubmatch(sc.Text()); m != nil {
			name = ""
			if strings.Contains(m[2], "video") {
				name = m[1]
			}
		}
	}
	return l
}

func parseDshowModes(out string) []Mode {
	var l []Mode
	for sc := lines(out); sc.Scan(); {
		m := reDshowMode.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		w, _ := strconv.Atoi(m[3])
		h, _ := strconv.Atoi(m[4])
		fps, _ := strconv.ParseFloat(m[5], 64)
		md := Mode{Width: w, Height: h, FPS: fps, fps: m[5]}
		if m[1] == "vcodec" {
			if m[2] != "mjpeg" {
				continue // H.264 from the camera: its settings are out of reach
			}
			md.input = []string{"-vcodec", "mjpeg"}
		} else {
			md.input = []string{"-pixel_format", m[2]}
		}
		l = append(l, md)
	}
	return l
}
