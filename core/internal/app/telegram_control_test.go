package app_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/people"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/proto"
	"github.com/vnvr-app/vnvr-desktop/core/internal/app"
	"github.com/vnvr-app/vnvr-desktop/core/internal/fakes"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
)

func TestTelegramRemoteControlAndSecurity(t *testing.T) {
	api := fakes.NewTelegramAPI(botToken, "1001", "-100123", "9999")
	defer api.Close()

	var auditMu sync.Mutex
	var audits []string
	e := newEnv(t, func(d *app.Deps) {
		d.TelegramAPI = api.URL()
		d.TelegramPoll = 40 * time.Millisecond
		d.Audit = func(_ context.Context, a rpc.Actor, kind, target string, _ map[string]any) {
			if a.Kind == "telegram" {
				auditMu.Lock()
				audits = append(audits, kind+":"+target)
				auditMu.Unlock()
			}
		}
	})
	if err := e.app.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	c := e.connect()
	d := e.addHik(c)
	fe := &fakeEmbedder{e: good(1, 0)}
	e.app.SetPeople(&people.Store{DB: e.store.DB(), Vault: e.vault}, fe)

	var fam people.Person
	if err := call(c, rpc.MethodAIPeopleAdd, rpc.AIPeopleAddParams{Name: "Mẹ", Agreed: true}, &fam); err != nil {
		t.Fatal(err)
	}
	// Seed one pending review sighting.
	e.app.RecordPerson(d.ID, 1, proto.Message{
		Type: proto.TypePerson, Person: fam.ID, Confidence: "maybe", Score: 0.45, At: time.Now(), JPEG: []byte("review-jpg"),
	})

	// Add Telegram bot with Control=true linked to private chat "1001" AND a group "-100123".
	tok := botToken
	var bot rpc.NotifyIdentity
	if err := call(c, rpc.MethodNotifyIdentitySet, rpc.NotifyIdentitySetParams{
		Provider: "telegram",
		Name:     "VNVR Control",
		Enabled:  true,
		Control:  true,
		Token:    &tok,
		Chats:    []rpc.NotifyChat{{ID: "1001", Name: "Owner"}, {ID: "-100123", Name: "Group"}},
	}, &bot); err != nil {
		t.Fatal(err)
	}
	if !bot.Control {
		t.Fatalf("expected bot.Control=true: %+v", bot)
	}
	// Give the poller a moment to finish initial backlog drain.
	time.Sleep(150 * time.Millisecond)

	// 1. Unauthorized private chat & negative group chat MUST be silently ignored.
	api.Push("9999", "Stranger", "/ai off")
	api.Push("-100123", "Group", "/ai off")
	time.Sleep(200 * time.Millisecond)
	if len(api.Messages()) != 0 || ai.Paused(context.Background(), e.store) {
		t.Fatalf("unauthorized or group command must be ignored: msgs=%+v paused=%v", api.Messages(), ai.Paused(context.Background(), e.store))
	}

	// 2. Authorized /menu@vnvr_test_bot returns inline keyboard panel.
	api.Push("1001", "Owner", "/menu@vnvr_test_bot")
	waitFor(t, "menu reply", func() bool { return len(api.Messages()) >= 1 })
	if m := api.Messages()[0]; m.Method != "sendMessage" || !strings.Contains(m.Markup, "inline_keyboard") || !strings.Contains(m.Text, "VNVR") {
		t.Fatalf("unexpected menu reply: %+v", m)
	}

	// 3. /snap 1 captures live JPEG and sends via sendPhoto.
	before := len(api.Messages())
	api.Push("1001", "Owner", "/snap 1")
	waitFor(t, "snap photo", func() bool {
		for _, m := range api.Messages()[before:] {
			if m.Method == "sendPhoto" && len(m.Photo) > 0 {
				return true
			}
		}
		return false
	})

	// 4. Inline callback ai:off & ai:on toggle AI paused setting + answerCallbackQuery.
	before = len(api.Messages())
	api.PushCallback("1001", "Owner", "cb1", "ai:off")
	waitFor(t, "ai off", func() bool { return ai.Paused(context.Background(), e.store) })
	api.PushCallback("1001", "Owner", "cb2", "ai:on")
	waitFor(t, "ai on", func() bool { return !ai.Paused(context.Background(), e.store) })

	// 5. Inline callback al:24 & al:0 toggle Home Auto-Learn.
	api.PushCallback("1001", "Owner", "cb3", "al:24")
	waitFor(t, "autolearn on", func() bool { return e.app.DiscoverPeople(context.Background()) })
	api.PushCallback("1001", "Owner", "cb4", "al:0")
	waitFor(t, "autolearn off", func() bool { return !e.app.DiscoverPeople(context.Background()) })

	// 6. Face review callback rvl:<id> confirms & learns face.
	var pending rpc.AIPeopleSeen
	if err := call(c, rpc.MethodAIPeopleSeen, rpc.AIPeopleSeenParams{Review: true}, &pending); err != nil || len(pending.Seen) != 1 {
		t.Fatalf("expected 1 review sighting: %+v %v", pending, err)
	}
	api.PushCallback("1001", "Owner", "cb5", "rvl:"+string(rune(0))) // invalid id safely ignored
	api.PushCallback("1001", "Owner", "cb6", "rvl:"+int64Str(pending.Seen[0].ID))
	waitFor(t, "review cleared", func() bool {
		var r rpc.AIPeopleSeen
		_ = call(c, rpc.MethodAIPeopleSeen, rpc.AIPeopleSeenParams{Review: true}, &r)
		return r.Review == 0
	})

	// 7. /mute 60 persists MutedUntil and /mute off clears it.
	api.Push("1001", "Owner", "/mute 60")
	waitFor(t, "muted", func() bool {
		var cfg rpc.NotifyConfig
		_ = call(c, rpc.MethodNotifyConfigGet, nil, &cfg)
		return len(cfg.Identities) == 1 && cfg.Identities[0].MutedUntil != ""
	})
	api.Push("1001", "Owner", "/mute off")
	waitFor(t, "unmuted", func() bool {
		var cfg rpc.NotifyConfig
		_ = call(c, rpc.MethodNotifyConfigGet, nil, &cfg)
		return len(cfg.Identities) == 1 && cfg.Identities[0].MutedUntil == ""
	})

	auditMu.Lock()
	joined := strings.Join(audits, ",")
	auditMu.Unlock()
	for _, want := range []string{"telegram.ai", "telegram.autolearn", "telegram.review", "telegram.mute"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing audit %s in %s", want, joined)
		}
	}
}

func int64Str(v int64) string {
	const digits = "0123456789"
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = digits[v%10]
		v /= 10
	}
	return string(buf[i:])
}
