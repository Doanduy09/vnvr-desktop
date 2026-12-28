package drivers

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLoginGate(t *testing.T) {
	refused := func(err error) bool { return errors.Is(err, ErrAuth) }
	run := func(answer error) (tries int32, errs []error) {
		var g LoginGate[string]
		var n atomic.Int32
		var wg sync.WaitGroup
		errs = make([]error, 16)
		for i := range errs {
			wg.Go(func() {
				errs[i] = g.Do(context.Background(), "k", refused, func() error {
					n.Add(1)
					time.Sleep(20 * time.Millisecond)
					return answer
				})
			})
		}
		wg.Wait()
		return n.Load(), errs
	}
	if n, errs := run(ErrAuth); n != 1 || !errors.Is(errs[15], ErrAuth) {
		t.Fatalf("a refused login was tried %d times", n)
	}
	if n, _ := run(nil); n != 16 {
		t.Fatalf("%d of 16 calls ran", n)
	}
	if n, _ := run(ErrUnreachable); n != 16 { // says nothing about the login
		t.Fatalf("%d of 16 calls ran", n)
	}

	var g LoginGate[string]
	_ = g.Do(context.Background(), "old", refused, func() error { return ErrAuth })
	if g.Refused("old") == nil || g.Refused("new") != nil {
		t.Fatal("the refusal is for one login only")
	}
}
