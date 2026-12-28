package ai

import (
	"bytes"
	"log/slog"
	"strings"
	"sync"
)

// Limits on what is kept of one sidecar's stderr.
const (
	maxSidecarLine = 4 << 10
	maxCrashLines  = 400
)

// sidecarLog takes vnvr-ai's stderr: its warnings go to the core's log, and
// so does the whole report of a crash. Go ends that report with the
// processor's registers, so its first line, not the last, says what happened.
type sidecarLog struct {
	log *slog.Logger

	mu    sync.Mutex
	buf   []byte
	last  string
	crash []string
}

func (l *sidecarLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.buf = append(l.buf, p...)
	for {
		i := bytes.IndexByte(l.buf, '\n')
		if i < 0 {
			break
		}
		l.line(string(l.buf[:i]))
		l.buf = l.buf[i+1:]
	}
	if len(l.buf) > maxSidecarLine {
		l.line(string(l.buf))
		l.buf = nil
	}
	return len(p), nil
}

func (l *sidecarLog) line(s string) {
	s = strings.TrimRight(s, "\r")
	if len(l.crash) > 0 || crashStart(s) {
		if len(l.crash) < maxCrashLines {
			l.crash = append(l.crash, s)
		}
		return
	}
	if strings.TrimSpace(s) == "" {
		return
	}
	l.last = s
	if strings.Contains(s, "level=WARN") || strings.Contains(s, "level=ERROR") {
		l.log.Warn("vnvr-ai", "line", s)
	} else {
		l.log.Debug("vnvr-ai", "line", s)
	}
}

// crashStart recognises the first line of Go's report of a crash. "Exception"
// is one in a DLL or driver on Windows, with its code and address.
func crashStart(s string) bool {
	for _, p := range []string{"Exception 0x", "panic: ", "fatal error: ", "runtime: ", "SIG", "unexpected fault address "} {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// end is called once the sidecar has ended: it logs a crash in full and
// returns the line that says why it ended.
func (l *sidecarLog) end() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.buf) > 0 {
		l.line(string(l.buf))
		l.buf = nil
	}
	if len(l.crash) == 0 {
		return l.last
	}
	l.log.Error("vnvr-ai crashed", "report", strings.Join(l.crash, "\n"))
	return "vnvr-ai crashed: " + l.crash[0]
}
