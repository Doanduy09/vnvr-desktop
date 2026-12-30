package flows

import (
	"strings"
	"testing"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/pybox"
)

func TestPython(t *testing.T) {
	const key = "abcdefghijklmnop"
	f := flow(t, Cfg{}, "s.out>p p.yes>h h.yes>c h.no>x c.yes>y", n("p", Plate, Cfg{}),
		n("h", Python, Cfg{Key: key, Code: "def run(data): ...", Picture: true, Fields: []Pair{{"plate", "{plate}"}, {"say", "at {camera}"}, {"none", "{reply.x}"}, {"", "x"}}}),
		n("c", Cond, Cfg{Left: "reply", Pick: "n", Op: OpMore, Value: "2"}),
		n("x", Mark, Cfg{Label: "failed"}), n("y", Speak, Cfg{Text: "{reply.n}"}))
	const sent = `python {"none":null,"plate":"5\"1","say":"at Gate"} x `
	for reply, want := range map[string]string{`{"n": 3}`: sent + "speak:computer:3", `{"n": 1}`: strings.TrimSpace(sent), "": sent + "mark:failed"} {
		d := &fake{reply: reply}
		run(t, f, d, func(e *Engine, runs func() []Run) {
			e.Observe(Event{Type: Plate, Cam: cam, At: time.Now(), Plate: `5"1`, Picture: []byte("x")})
			s := runs()[0].Steps[1]
			if got := strings.Join(d.list(), " "); got != want {
				t.Errorf("%s: %s", reply, got)
			}
			if s.Data["log"] != "log" || s.Data["body"] != reply || (s.Error != "") != (reply == "") {
				t.Errorf("%+v", s)
			}
		})
	}
	for _, c := range []Cfg{{Key: "../x"}, {Key: key, Packages: []string{"--index-url=x"}}, {Key: key, Code: strings.Repeat("x", MaxCode+1)}} {
		if c.CheckPython() == nil {
			t.Errorf("accepted %.60v", c)
		}
	}
	a := Cfg{Code: "x", Packages: []string{"b", "a"}, Hosts: []string{"off.vn"}}
	same := Cfg{Code: "x", Packages: []string{"a", "b"}, Fields: []Pair{{"n", "1"}}}
	if a.CodeID() != same.CodeID() {
		t.Error("asks again for nothing")
	}
	for _, c := range []Cfg{{Code: "x "}, {Code: "x"}, {Code: "x", Packages: a.Packages, Internet: true, Hosts: a.Hosts}, {Code: "x", Packages: a.Packages, Picture: true}} {
		if c.CodeID() == a.CodeID() {
			t.Errorf("does not ask for %v", c)
		}
	}
	// Another state of a project is other code; its branch is only a name.
	r := pybox.Repo{Name: "an/news", Commit: strings.Repeat("a", 40), Sum: strings.Repeat("b", 64)}
	other, named := r, r
	other.Sum, named.Ref = strings.Repeat("c", 64), "dev"
	with := func(r pybox.Repo) string { return (&Cfg{Code: "x", Packages: a.Packages, Repo: &r}).CodeID() }
	if with(r) == a.CodeID() || with(r) == with(other) || with(r) != with(named) {
		t.Error("project")
	}
	// Numbers and lists of an answer keep their type.
	c := Cfg{Fields: []Pair{{"a", " {reply.n} "}, {"b", "{reply.l}"}, {"c", "n={reply.n}"}}}
	got := c.Sample(map[string]string{"reply": `{"n":4,"l":[1]}`})
	if got["a"] != 4.0 || len(got["b"].([]any)) != 1 || got["c"] != "n=4" {
		t.Errorf("%v", got)
	}
}
