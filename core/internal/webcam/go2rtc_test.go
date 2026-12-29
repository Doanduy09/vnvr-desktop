package webcam

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"os/exec"
	"testing"
	"time"
)

// TestRealGo2rtc plays a camera through the real video engine, as live view
// and recording do. VNVR_GO2RTC=…/go2rtc with the variables of TestRealFFmpeg.
func TestRealGo2rtc(t *testing.T) {
	bin, ff, sample := os.Getenv("VNVR_GO2RTC"), os.Getenv("VNVR_FFMPEG"), os.Getenv("VNVR_WEBCAM_SAMPLE")
	if bin == "" || ff == "" || sample == "" {
		t.Skip("needs VNVR_GO2RTC, VNVR_FFMPEG and VNVR_WEBCAM_SAMPLE")
	}
	s := start(t, &fake{})
	s.src, s.stall = fileSource{ffmpegSource{ff, "darwin"}, sample}, 5*time.Second
	const api = "127.0.0.1:41984"
	cmd := exec.Command(bin, "-config", `{"api":{"listen":"`+api+`"},"rtsp":{"listen":""},"webrtc":{"listen":""},"srtp":{"listen":""},"streams":{"cam":"`+s.Address("cam")+`"}}`)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	eventually(t, "go2rtc did not start", func() bool {
		r, err := http.Get("http://" + api + "/api")
		if err == nil {
			r.Body.Close()
		}
		return err == nil
	})
	begin := time.Now()
	res, err := http.Get("http://" + api + "/api/stream.mp4?src=cam&duration=6")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	t.Logf("%s, %d bytes in %v", res.Header.Get("Content-Type"), len(b), time.Since(begin))
	if !bytes.Contains(b[:min(len(b), 4096)], []byte("avc1")) || len(b) < 50_000 {
		t.Fatalf("no H.264 video (%d bytes)", len(b))
	}
	if out := os.Getenv("VNVR_WEBCAM_OUT"); out != "" {
		_ = os.WriteFile(out, b, 0o600)
	}
	eventually(t, "the camera stays on", func() bool { s.mu.Lock(); defer s.mu.Unlock(); return len(s.captures) == 0 })
}
