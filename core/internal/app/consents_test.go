package app

import (
	"os"
	"strings"
	"testing"
)

// The backup package names these settings itself: a new name here must reach it.
func TestBackupKnowsTheConsents(t *testing.T) {
	b, err := os.ReadFile("../backup/service.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{pythonKey, mcpKey} {
		if !strings.Contains(string(b), `"`+k+`"`) {
			t.Errorf("a restored backup keeps %s", k)
		}
	}
}
