package app

import (
	"testing"
	"time"
)

func TestFlowFails(t *testing.T) {
	var x flowFails
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	step := func(name string, failed bool, after time.Duration, tell bool, more int, well bool) {
		t.Helper()
		a, b, c := x.note("f/n", failed, at.Add(after))
		if a != tell || b != more || c != well {
			t.Fatalf("%s: %v %d %v", name, a, b, c)
		}
	}
	step("fine", false, 0, false, 0, false)
	step("fails", true, 0, true, 0, false)
	step("again", true, time.Minute, false, 0, false)
	step("again", true, 2*time.Minute, false, 0, false)
	step("an hour on", true, time.Hour, true, 2, false)
	step("works", false, 2*time.Hour, false, 0, true)
	step("still works", false, 2*time.Hour, false, 0, false)
	step("fails anew", true, 2*time.Hour, true, 0, false)
}
