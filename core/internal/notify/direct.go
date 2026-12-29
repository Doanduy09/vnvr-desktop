package notify

import (
	"context"
	"errors"
	"slices"
)

// Direct sends one message now to chats of a bot (none: all of them) and says
// how it went. A chat that is no longer linked gets nothing. The caller
// decides when to send: alert rules and quiet hours do not apply, and the bot
// need not be on for alerts.
func (n *Notifier) Direct(ctx context.Context, provider string, chats []string, text string, img []byte) error {
	n.load(ctx)
	n.mu.Lock()
	bot, token, linked, name := &n.bot, n.tgToken, slices.Clone(n.tg.ChatIDs), "Telegram"
	if provider == Zalo {
		bot, token, linked, name = &n.zalo, n.zlToken, slices.Clone(n.zl.ChatIDs), "Zalo"
	} else if provider != Telegram {
		n.mu.Unlock()
		return ErrUnknownProvider
	}
	n.mu.Unlock()
	if token == "" {
		return ErrNoToken
	}
	if len(chats) > 0 {
		linked = slices.DeleteFunc(linked, func(c string) bool { return !slices.Contains(chats, c) })
	}
	if len(linked) == 0 {
		return ErrNoChats
	}
	if len(img) == 0 {
		img = nil
	}
	var errs []error
	for _, c := range linked {
		var last error
		send := n.botSend(ctx, bot, token, c, text, img)
		n.deliver(ctx, name, func() error { last = send(); return last })
		errs = append(errs, last)
	}
	return errors.Join(errs...)
}

// Call posts p to an address of the user's, unsigned.
func (n *Notifier) Call(ctx context.Context, address string, p WebhookPayload) error {
	if !ValidWebhookURL(address) {
		return ErrNoURL
	}
	var last error
	n.deliver(ctx, "Webhook", func() error { last = n.hook.Post(ctx, address, "", p); return last })
	return last
}
