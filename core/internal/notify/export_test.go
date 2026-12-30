package notify

import (
	"context"
	"strings"
)

// Config is a bot in short: the tests of alerts need one per provider, under
// the provider's name as the bots of older versions are.
type Config struct {
	Enabled    bool     `json:"enabled"`
	ChatIDs    []string `json:"chatIds"`
	QuietStart string   `json:"quietStart"`
	QuietEnd   string   `json:"quietEnd"`
}

func DefaultConfig() Config { return Config{ChatIDs: []string{}} }

func (n *Notifier) setBot(ctx context.Context, provider string, c Config, token *string) error {
	n.load(ctx)
	i := Identity{ID: provider, Provider: provider, Enabled: c.Enabled, QuietStart: c.QuietStart, QuietEnd: c.QuietEnd}
	for _, id := range c.ChatIDs {
		i.Chats = append(i.Chats, Chat{ID: id})
	}
	if token != nil && strings.TrimSpace(*token) != "" {
		t, err := checkToken(provider, *token)
		if err != nil {
			return err
		}
		token = &t
	}
	_, err := n.put(ctx, i, token)
	return err
}

func (n *Notifier) bot(ctx context.Context, provider string) (Config, string) {
	for _, v := range n.Identities(ctx) {
		if v.ID == provider {
			return Config{v.Enabled, v.chatIDs(), v.QuietStart, v.QuietEnd}, v.Masked
		}
	}
	return DefaultConfig(), ""
}

func (n *Notifier) SetConfig(ctx context.Context, c Config, t *string) error {
	return n.setBot(ctx, Telegram, c, t)
}
func (n *Notifier) SetZaloConfig(ctx context.Context, c Config, t *string) error {
	return n.setBot(ctx, Zalo, c, t)
}
func (n *Notifier) Config(ctx context.Context) (Config, string)     { return n.bot(ctx, Telegram) }
func (n *Notifier) ZaloConfig(ctx context.Context) (Config, string) { return n.bot(ctx, Zalo) }
