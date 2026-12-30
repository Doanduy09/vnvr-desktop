package web

import "testing"

// Handlers that ask for the password must be ones it can be typed for.
func TestScenariosCanBeConfirmed(t *testing.T) {
	for _, m := range []string{"flows.save", "flows.turn", "flows.run", "flows.send", "python.agree", "python.install", "python.try", "python.repo"} {
		if !confirmable(m) {
			t.Error(m)
		}
	}
}
