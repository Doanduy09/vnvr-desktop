package pybox

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	seatbelt = "/usr/bin/sandbox-exec"
	certFile = "/private/etc/ssl/cert.pem"
)

func canBox() bool { return exists(seatbelt) }

// boxed is Python under a Seatbelt profile that denies all it does not name:
// no other files, programs, Keychain or system services, no network but the
// port of the proxy (0: none). process-info has to be denied by name: without
// that line the arguments of every other program could be read.
func (b *Box) boxed(ctx context.Context, s spec, port int) (*exec.Cmd, error) {
	real := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return p
	}
	home, write := real(b.Home()), real(s.write)
	py := real(b.python())
	read := []string{home, write}
	for _, d := range s.read {
		read = append(read, real(d))
	}
	if s.source != "" {
		read = append(read, real(s.source))
	}
	var p strings.Builder
	p.WriteString(`(version 1)
(deny default)
(deny process-info*)
(allow process-info* (target self))
(allow sysctl-read (sysctl-name-prefix "hw.") (sysctl-name "kern.osproductversion" "kern.osversion" "kern.osrelease" "kern.ostype" "kern.version" "kern.hostname" "kern.maxfilesperproc" "kern.argmax" "security.mac.lockdown_mode_state"))
(allow file-read* (literal "/") (literal "/dev/null") (literal "/dev/random") (literal "/dev/urandom")
  (subpath "/usr/lib") (subpath "/System/Library") (subpath "/System/Volumes/Preboot/Cryptexes") (literal "` + certFile + `"))
(allow file-write-data (literal "/dev/null"))
`)
	fmt.Fprintf(&p, "(allow process-exec (literal %s))\n", quote(py))
	for _, d := range read {
		fmt.Fprintf(&p, "(allow file-read* (subpath %s))\n", quote(d))
		// Python looks at the folders above; what else is in them stays unseen.
		for up := filepath.Dir(d); up != "/"; up = filepath.Dir(up) {
			fmt.Fprintf(&p, "(allow file-read-metadata (literal %s))\n", quote(up))
		}
	}
	fmt.Fprintf(&p, "(allow file-write* (subpath %s))\n", quote(write))
	// The folder itself stays: a link in its place would open whatever it
	// points at to the next run.
	fmt.Fprintf(&p, "(deny file-write-unlink file-write-create (literal %s))\n", quote(write))
	// What the code downloads or writes cannot be loaded as machine code.
	fmt.Fprintf(&p, "(deny file-map-executable (subpath %s))\n", quote(write))
	if s.source != "" {
		fmt.Fprintf(&p, "(deny file-map-executable (subpath %s))\n", quote(real(s.source)))
	}
	if port > 0 {
		fmt.Fprintf(&p, "(allow network-outbound (remote tcp \"localhost:%d\"))\n", port)
	}
	if _, err := os.Stat(py); err != nil {
		return nil, ErrMissing
	}
	return exec.CommandContext(ctx, seatbelt, append([]string{"-p", p.String(), py}, s.args...)...), nil
}

func quote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// memory a process holds, in bytes; 0 when not known. ps would leave out what
// macOS has compressed.
func memory(pid int) int64 {
	out, _ := exec.Command("/usr/bin/top", "-l", "1", "-pid", fmt.Sprint(pid), "-stats", "mem").Output()
	l := strings.Split(strings.TrimSpace(string(out)), "\n")
	var n int64
	var unit string
	_, _ = fmt.Sscanf(l[len(l)-1], "%d%1s", &n, &unit)
	return n << map[string]int{"K": 10, "M": 20, "G": 30}[unit]
}
