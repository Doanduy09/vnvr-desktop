package notify_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/fakes"
	"github.com/vnvr-app/vnvr-desktop/core/internal/notify"
)

func waitLink(t *testing.T, n *notify.Notifier, id, want string) notify.LinkState {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		st := n.LinkStatus(id)
		if st.State == want {
			return st
		}
		if time.Now().After(deadline) {
			t.Fatalf("link state %q, want %q (%v)", st.State, want, st.Err)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestVerify(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	info, err := e.n.Verify(ctx, notify.Telegram, " "+token)
	if err != nil || info.ID != "4242" || info.Name != "VNVR Test (@vnvr_test_bot)" {
		t.Fatalf("verify %+v %v", info, err)
	}
	if _, err := e.n.Verify(ctx, notify.Telegram, "123:wrongwrongwrongwrongwrong"); !errors.Is(err, notify.ErrBadToken) {
		t.Fatalf("wrong token: %v", err)
	}
	if _, err := e.n.Verify(ctx, notify.ZaloChat, token); !errors.Is(err, notify.ErrUnknownProvider) {
		t.Fatalf("not a bot: %v", err)
	}
	if l := e.n.Identities(ctx); len(l) != 0 {
		t.Fatal("verify saved the token")
	}
}

func addBot(t *testing.T, n *notify.Notifier, provider, name, tok string) notify.Identity {
	t.Helper()
	i, err := n.SetIdentity(context.Background(), notify.Identity{Provider: provider, Name: name, Enabled: true}, &tok)
	if err != nil {
		t.Fatal(err)
	}
	return i
}

func TestLinkTelegramChat(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	e.api.Push("1001", "Old", "a message from before the code") // skipped
	id := addBot(t, e.n, notify.Telegram, "", token).ID
	st, err := e.n.StartLink(ctx, id, false)
	if err != nil || st.State != notify.LinkWaiting || len(st.Code) != 6 || st.BotName == "" {
		t.Fatalf("start %+v %v", st, err)
	}
	e.api.Push("-100200", "Family", "hello")
	e.api.Push("-100200", "Family", "code "+st.Code)
	done := waitLink(t, e.n, id, notify.LinkLinked)
	if done.ChatID != "-100200" || done.ChatName != "Family" || done.Code != "" {
		t.Fatalf("linked %+v", done)
	}
	i, _ := e.n.Identity(ctx, id)
	if !i.Enabled || !slices.Equal(i.Chats, []notify.Chat{{ID: "-100200", Name: "Family"}}) {
		t.Fatalf("saved %+v", i)
	}
	m := waitMsgs(t, e.api, 1)
	if m[0].ChatID != "-100200" || !strings.Contains(m[0].Text, "VNVR") {
		t.Fatalf("confirmation %+v", m)
	}
	if !slices.Equal(e.n.Ready(ctx), []string{id}) {
		t.Fatal("not ready after linking")
	}
}

func TestLinkZaloWebhookAndCancel(t *testing.T) {
	zapi := fakes.NewTelegramAPI(zaloToken, "6ede9afa66b88fe6d6a9")
	zapi.Zalo = true
	zapi.SetWebhook(true)
	t.Cleanup(zapi.Close)
	e := newEnv(t, func(o *notify.Options) { o.ZaloURL = zapi.URL(); o.LinkPoll = 50 * time.Millisecond })
	ctx := context.Background()
	id := addBot(t, e.n, notify.Zalo, "", zaloToken).ID
	if _, err := e.n.StartLink(ctx, id, false); !errors.Is(err, notify.ErrWebhookSet) {
		t.Fatalf("webhook: %v", err)
	}
	st, err := e.n.StartLink(ctx, id, true)
	if err != nil || st.BotName != "Bot VNVR Test" {
		t.Fatalf("start %+v %v", st, err)
	}
	// Cancel, then start again: the old code no longer links.
	e.n.CancelLink(id)
	if e.n.LinkStatus(id).State != notify.LinkStopped {
		t.Fatal("not stopped")
	}
	st2, err := e.n.StartLink(ctx, id, false)
	if err != nil {
		t.Fatal(err)
	}
	zapi.Push("6ede9afa66b88fe6d6a9", "Ted", st.Code+"x")
	time.Sleep(150 * time.Millisecond)
	if e.n.LinkStatus(id).State != notify.LinkWaiting {
		t.Fatal("old code linked")
	}
	zapi.Push("6ede9afa66b88fe6d6a9", "Ted", st2.Code)
	done := waitLink(t, e.n, id, notify.LinkLinked)
	if done.ChatID != "6ede9afa66b88fe6d6a9" || done.ChatName != "Ted" {
		t.Fatalf("linked %+v", done)
	}
}

func TestLinkExpires(t *testing.T) {
	now := time.Now()
	e := newEnv(t, func(o *notify.Options) {
		o.Now = func() time.Time { return now.Add(-notify.LinkTTL + 100*time.Millisecond) }
		o.LinkPoll = 30 * time.Millisecond
	})
	id := addBot(t, e.n, notify.Telegram, "", token).ID
	if _, err := e.n.StartLink(context.Background(), id, false); err != nil {
		t.Fatal(err)
	}
	waitLink(t, e.n, id, notify.LinkExpired)
}
