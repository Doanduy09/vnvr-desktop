package notify

import (
	"context"
	"testing"
	"time"
)

func TestWebhookPatience(t *testing.T) {
	w := &Webhook{}
	limited, end := context.WithTimeout(context.Background(), time.Hour)
	defer end()
	for name, c := range map[string]struct {
		ctx  context.Context
		want time.Duration
	}{
		"as usual":             {limited, 20 * time.Second},
		"a limit of the user":  {Patient(limited), 0},
		"never without an end": {Patient(context.Background()), 20 * time.Second},
	} {
		if got := w.client(c.ctx).Timeout; got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
