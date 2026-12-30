package flows

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"

	"github.com/vnvr-app/vnvr-desktop/core/internal/pybox"
)

// MaxCode of a Python block, in bytes.
const MaxCode = 50000

func (c *Cfg) checkPython() error {
	if len(c.Code) > MaxCode || len(c.Fields) > maxPairs || len(c.Packages) > pybox.MaxPackages || len(c.Hosts) > 30 {
		return bad("too much in one block")
	}
	if !pybox.ValidKey(c.Key) {
		return bad("key")
	}
	if c.Repo != nil && !c.Repo.Valid() {
		return bad("project")
	}
	for _, p := range c.Fields {
		if len(p.Name) > 200 || len(p.Value) > 8192 {
			return bad("value too long")
		}
	}
	for _, h := range c.Hosts {
		if !pybox.ValidHost(h) {
			return bad("site %q", h)
		}
	}
	for _, p := range c.Packages {
		if !pybox.ValidPackage(p) {
			return bad("package %q", p)
		}
	}
	return nil
}

// CheckPython checks the settings of a Python block on its own.
func (c *Cfg) CheckPython() error { return c.check(Python) }

// CodeID stands for what the user agrees to: the code, its packages and
// project, where it may go and whether it gets pictures. A change of any needs a new yes.
func (c *Cfg) CodeID() string {
	sorted := func(l []string) []string { l = slices.Clone(l); slices.Sort(l); return slices.Compact(l) }
	hosts := []string{}
	if c.Internet {
		hosts = sorted(c.Hosts)
	}
	l := []any{c.Code, append([]string{}, sorted(c.Packages)...), c.Internet, hosts, c.Picture}
	if c.Repo != nil {
		l = append(l, c.Repo.Name, c.Repo.Commit, c.Repo.Sum, c.Repo.Dir)
	}
	b, _ := json.Marshal(l)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// Inputs of a Python block: only what the user listed. The code itself is
// never filled in, so a value cannot become code.
func (c *Cfg) Inputs(vals map[string]string) map[string]any {
	out := map[string]any{}
	for _, p := range c.Fields {
		if p.Name != "" {
			out[p.Name] = typed(p.Value, vals)
		}
	}
	return out
}

// Sample is Inputs with values the user gave to try it, tokens by name.
func (c *Cfg) Sample(vals map[string]string) map[string]any { return c.Inputs(samples(vals)) }

// python runs the code: Yes with what it returned as the answer, No when it
// failed.
func (r *runner) python(ctx context.Context, n *Node, st *state) (port, note string, err error) {
	c := &n.Cfg
	st.reply, st.status, st.body = "", "", ""
	var jpg []byte
	if c.Picture {
		if jpg, err = r.picture(ctx, st); err != nil {
			return No, "", err
		}
	}
	out, log, err := r.e.o.Deps.Python(ctx, *c, c.Inputs(r.values(st)), jpg)
	st.log = log
	if err != nil {
		return No, "", err
	}
	st.body, st.reply = string(out), picked(out, "")
	var s string
	if json.Unmarshal(out, &s) == nil {
		st.reply = cut(s, maxReply)
	}
	return Yes, cut(st.reply, maxValue), nil
}
