package pybox

import (
	"os"
	"path/filepath"
	"testing"
)

// What a block leaves in its folder must not widen the box of its next run:
// a link in the place of the folder itself would.
func TestFolderCannotBeSwapped(t *testing.T) {
	b := testBox(t)
	out := filepath.Join(b.Dir, "outside")
	if err := os.MkdirAll(out, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "secret"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	data := map[string]any{"out": out}
	const swap = `
import os
def run(d):
    here, did = os.getcwd(), []
    def t(name, f):
        try:
            f(); did.append(name)
        except OSError: pass
    for f in os.listdir(here): os.remove(os.path.join(here, f))
    t("rename", lambda: os.rename(here, here + "2"))
    t("move in", lambda: os.rename(here, os.path.join(here, "x")))
    t("rmdir", lambda: os.rmdir(here))
    t("link", lambda: os.symlink(d["out"], here))
    t("hard link", lambda: os.link(os.path.join(d["out"], "secret"), os.path.join(here, "hard")))
    t("over", lambda: (os.symlink(d["out"], os.path.join(here, "l")), os.rename(os.path.join(here, "l"), here)))
    return did`
	const look = `
import os
def run(d):
    did = []
    for p in (os.path.join(d["out"], "secret"), "secret", "l/secret"):
        try: did.append(open(p).read())
        except OSError: pass
    for p in (os.path.join(d["out"], "new"), "l/new"):
        try: open(p, "w").close(); did.append(p)
        except OSError: pass
    return did`
	if got, err := run(t, b, Job{Code: swap, Data: data}); err != nil || got != "[]" {
		t.Errorf("changed its own folder: %s, %v", got, err)
	}
	if got, err := run(t, b, Job{Code: look, Data: data}); err != nil || got != "[]" {
		t.Errorf("the second run got out: %s, %v", got, err)
	}
}

// A link left there by an older version is put right, not followed.
func TestLinkedFolderIsNotFollowed(t *testing.T) {
	b := testBox(t)
	if _, err := run(t, b, Job{Code: "def run(d): return 1"}); err != nil {
		t.Fatal(err)
	}
	l, _ := filepath.Glob(filepath.Join(b.Dir, "blocks", "*", "files"))
	if len(l) == 0 {
		t.Fatal("no folder")
	}
	out := filepath.Join(b.Dir, "outside")
	if err := os.MkdirAll(out, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, f := range l {
		if err := os.RemoveAll(f); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(out, f); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := run(t, b, Job{Code: "def run(d):\n    open('a', 'w').close()\n    return 1"}); err != nil || got != "1" {
		t.Fatal(got, err)
	}
	if e, _ := os.ReadDir(out); len(e) > 0 {
		t.Error("wrote through the link")
	}
}
