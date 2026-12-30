package zca

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/jpeg"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/fakes"
)

func within(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func signIn(t *testing.T, z *fakes.Zalo) (*Account, Profile) {
	t.Helper()
	a, p, err := SignIn(within(t), z, func(Step) {})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	return a, p
}

func TestSignInAndSend(t *testing.T) {
	z := &fakes.Zalo{UID: "555", Name: "Cửa hàng"}
	var steps []Step
	a, p, err := SignIn(within(t), z, func(s Step) { steps = append(steps, s) })
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if p.ID != "555" || p.Name != "Cửa hàng" || len(steps) != 2 || steps[1].Name != "Cửa hàng" {
		t.Fatalf("%+v %+v", p, steps)
	}
	if want, _ := base64.StdEncoding.DecodeString(fakes.ZaloQR); !bytes.Equal(steps[0].QR, want) {
		t.Fatal("the QR code is not the one of Zalo")
	}
	ts, err := a.Threads(within(t))
	if err != nil || len(ts) != 3 || ts[0] != (Thread{"1001", "Lan Anh", false}) || ts[1].Name != "Minh" || ts[2] != (Thread{"9001", "Gia đình", true}) {
		t.Fatalf("%+v %v", ts, err)
	}
	const text = "🔔 Có người\nở cổng + sân & 100%"
	if err := a.Send(within(t), "1001", false, text, nil); err != nil {
		t.Fatal(err)
	}
	var jpg bytes.Buffer
	_ = jpeg.Encode(&jpg, image.NewRGBA(image.Rect(0, 0, 64, 48)), nil)
	if err := a.Send(within(t), "9001", true, text, jpg.Bytes()); err != nil {
		t.Fatal(err)
	}
	s := z.Sent()
	if len(s) != 2 || s[0].To != "1001" || s[0].Text != text || s[0].Group {
		t.Fatalf("%+v", s)
	}
	if s[1].To != "9001" || s[1].Text != text || !s[1].Group || !bytes.Equal(s[1].Picture, jpg.Bytes()) {
		t.Fatalf("picture: %q %q %v %d", s[1].To, s[1].Text, s[1].Group, len(s[1].Picture))
	}
	// The saved sign-in opens the account again, without the phone.
	b, p2, err := Open(within(t), z, a.Session())
	if err != nil || p2.ID != "555" {
		t.Fatal(p2, err)
	}
	if err := b.SignOut(within(t)); err != nil && !z.LoggedOut() {
		t.Fatal(err)
	}
}

func TestSignInFails(t *testing.T) {
	if _, _, err := SignIn(within(t), &fakes.Zalo{Declined: true}, func(Step) {}); !errors.Is(err, ErrDeclined) {
		t.Fatal(err)
	}
	if _, _, err := SignIn(within(t), &fakes.Zalo{Down: true}, func(Step) {}); !errors.Is(err, ErrNetwork) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if _, _, err := SignIn(ctx, &fakes.Zalo{Scan: make(chan struct{})}, func(Step) {}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}

func TestSignedOut(t *testing.T) {
	z := &fakes.Zalo{UID: "555"}
	a, _ := signIn(t, z)
	z.Set(func(z *fakes.Zalo) { z.SignedOut = true })
	var e *Error
	if err := a.Send(within(t), "1001", false, "x", nil); !errors.As(err, &e) || e.Code != 102 {
		t.Fatal(err)
	}
	if _, _, err := Open(within(t), z, a.Session()); !errors.Is(err, ErrSignedOut) || strings.Contains(err.Error(), "good") {
		t.Fatal(err)
	}
	// No network is not a lost sign-in.
	z.Set(func(z *fakes.Zalo) { z.SignedOut, z.Down = false, true })
	if _, _, err := Open(within(t), z, a.Session()); !errors.Is(err, ErrNetwork) {
		t.Fatal(err)
	}
}

func TestOnlyHostsOfZalo(t *testing.T) {
	a, _ := signIn(t, &fakes.Zalo{UID: "1"})
	for _, u := range []string{"http://chat.zalo.me/", "https://evilzalo.me/", "https://zalo.me.evil.com/", "https://127.0.0.1/", "https://chat.zalo.me:8443/", "file:///etc/passwd"} {
		if _, _, err := a.do(t.Context(), u, "GET", nil, nil); err == nil || !strings.Contains(err.Error(), "not allowed") {
			t.Errorf("%s: %v", u, err)
		}
	}
}

// Asks the real Zalo for a QR code, which nobody scans. Off unless
// VNVR_ZALO_LIVE=1: it needs the internet.
func TestLiveQR(t *testing.T) {
	if os.Getenv("VNVR_ZALO_LIVE") != "1" {
		t.Skip("set VNVR_ZALO_LIVE=1")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	size := 0
	_, _, err := SignIn(ctx, nil, func(s Step) { size = len(s.QR); cancel() })
	if size == 0 {
		t.Fatal(err)
	}
	t.Log("QR code of", size, "bytes")
}
