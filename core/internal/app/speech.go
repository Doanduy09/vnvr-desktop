package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
	"github.com/vnvr-app/vnvr-desktop/core/internal/speech"
	"github.com/vnvr-app/vnvr-desktop/core/internal/vault"
)

// How sentences are read aloud: the voice and speed for the whole app, and
// the user's keys of the online services (in the vault).
const (
	speechKey      = "speech.settings"
	speechVaultKey = "speech."
)

type speechStored struct {
	Voice       string `json:"voice,omitempty"`
	Rate        int    `json:"rate,omitempty"`
	AzureRegion string `json:"azureRegion,omitempty"`
}

func (a *App) speechStored(ctx context.Context) speechStored {
	var s speechStored
	if v, err := a.d.Store.GetSetting(ctx, speechKey); err == nil && v != "" {
		_ = json.Unmarshal([]byte(v), &s)
	}
	if s.Rate < 50 || s.Rate > 200 {
		s.Rate = 100
	}
	if !speech.ValidVoice(s.Voice) {
		s.Voice = ""
	}
	return s
}

func (a *App) putSpeech(ctx context.Context, s speechStored) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return a.d.Store.SetSetting(ctx, speechKey, string(b))
}

func (a *App) speechAccount(service string) speech.Account {
	b, err := a.d.Vault.Get(speechVaultKey + service)
	if err != nil {
		return speech.Account{}
	}
	acc := speech.Account{Key: string(b)}
	if service == speech.Azure {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		acc.Region = a.speechStored(ctx).AzureRegion
	}
	return acc
}

// sentence fills in what is set for the whole app: voice "" and rate 0.
func (a *App) sentence(ctx context.Context, text, voice string, rate, volume int) speech.Say {
	s, lang := a.speechStored(ctx), a.speechLanguage(ctx)
	if voice == "" {
		voice = s.Voice
	}
	if voice == "" {
		voice = speech.DefaultVoice(lang, a.speechAccount(speech.Azure).Key != "")
	}
	if rate == 0 {
		rate = s.Rate
	}
	return speech.Say{Text: text, Lang: lang, Voice: voice, Rate: rate, Volume: volume}
}

func insteadWhy(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, speech.ErrKey):
		return "key"
	case errors.Is(err, speech.ErrNoKey):
		return "nokey"
	}
	return "service"
}

func (a *App) speechSettings(ctx context.Context) rpc.SpeechSettings {
	s := a.speechStored(ctx)
	return rpc.SpeechSettings{Voice: s.Voice, Rate: s.Rate, Used: a.sentence(ctx, "", "", 0, 0).Voice, Lang: a.speechLanguage(ctx),
		HasAzure: a.speechAccount(speech.Azure).Key != "", AzureRegion: s.AzureRegion, HasGoogle: a.speechAccount(speech.Google).Key != ""}
}

func (a *App) speechGet(ctx context.Context, _ *rpc.Session, _ json.RawMessage) (any, error) {
	return a.speechSettings(ctx), nil
}

func (a *App) speechSet(ctx context.Context, x *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.SpeechSetParams
	if err := rpc.DecodeParams(raw, &p); err != nil {
		return nil, err
	}
	if p.Voice != "" && !speech.ValidVoice(p.Voice) || p.Rate < 50 || p.Rate > 200 {
		return nil, invalid("Invalid parameters")
	}
	s := a.speechStored(ctx)
	s.Voice, s.Rate = p.Voice, p.Rate
	if err := a.putSpeech(ctx, s); err != nil {
		return nil, mapErr(err)
	}
	a.audit(ctx, x, "speech.voice", p.Voice, map[string]any{"rate": p.Rate})
	return a.speechSettings(ctx), nil
}

func (a *App) speechClient() *speech.Client {
	if h := a.flows.Load(); h != nil {
		return &h.say.Client
	}
	return &speech.Client{}
}

func speechErr(err error) error {
	switch {
	case errors.Is(err, speech.ErrKey):
		return invalid("The service refused this key. Check the key, and for Azure its region.")
	case errors.Is(err, speech.ErrNoKey):
		return invalid("Enter the key of this service first.")
	}
	return rpc.NewError(rpc.CodeUnsupported, "The voice service did not answer. Check the internet connection and, for Azure, the region.")
}

func (a *App) speechKeySet(ctx context.Context, x *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.SpeechKeySetParams
	if err := rpc.DecodeParams(raw, &p); err != nil {
		return nil, err
	}
	p.Key, p.Region = strings.TrimSpace(p.Key), strings.ToLower(strings.TrimSpace(p.Region))
	if p.Service != speech.Azure && p.Service != speech.Google || len(p.Key) > 500 || strings.ContainsAny(p.Key, "\r\n") {
		return nil, invalid("Invalid parameters")
	}
	if p.Key == "" {
		if err := a.d.Vault.Delete(speechVaultKey + p.Service); err != nil && !errors.Is(err, vault.ErrNotFound) {
			return nil, mapErr(err)
		}
		a.audit(ctx, x, "speech.key", p.Service, map[string]any{"removed": true})
		return a.speechSettings(ctx), nil
	}
	if !p.Accept {
		return nil, invalid("Confirm that sentences may be sent to this service.")
	}
	if p.Service == speech.Azure && !speech.ValidRegion(p.Region) {
		return nil, invalid("Enter the region of the Azure resource, such as southeastasia.")
	}
	if _, err := a.speechClient().Voices(ctx, p.Service, speech.Account{Key: p.Key, Region: p.Region}, nil); err != nil {
		a.log.Warn("speech: key not taken", "service", p.Service, "err", err)
		return nil, speechErr(err)
	}
	if p.Service == speech.Azure {
		s := a.speechStored(ctx)
		s.AzureRegion = p.Region
		if err := a.putSpeech(ctx, s); err != nil {
			return nil, mapErr(err)
		}
	}
	if err := a.d.Vault.Put(speechVaultKey+p.Service, []byte(p.Key)); err != nil {
		return nil, mapErr(err)
	}
	a.audit(ctx, x, "speech.key", p.Service, map[string]any{"set": true})
	return a.speechSettings(ctx), nil
}

func (a *App) speechVoices(ctx context.Context, _ *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.SpeechVoicesParams
	if err := rpc.DecodeParams(raw, &p); err != nil {
		return nil, err
	}
	langs := []string{"en"}
	if a.speechLanguage(ctx) == "vi" {
		langs = []string{"vi"}
	}
	l, err := a.speechClient().Voices(ctx, p.Service, a.speechAccount(p.Service), langs)
	if err != nil {
		return nil, speechErr(err)
	}
	if l == nil {
		l = []speech.Voice{}
	}
	return rpc.SpeechVoicesResult{Voices: l}, nil
}
