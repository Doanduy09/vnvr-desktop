package speech

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Services that read text aloud. A voice is written "service:name", or
// Computer for the voice the system has.
const (
	Computer = "computer"
	Azure    = "azure"  // Microsoft Azure Speech, with the user's key
	Google   = "google" // Google Cloud Text-to-Speech, with the user's key
)

var (
	// ErrKey: the service refused the key.
	ErrKey = errors.New("the key was refused")
	// ErrNoKey: the user has given no key for the service.
	ErrNoKey = errors.New("no key for this service")
)

// Voice is one a service has.
type Voice struct {
	ID     string `json:"id"` // "service:name"
	Name   string `json:"name"`
	Lang   string `json:"lang"`             // "vi-VN"
	Gender string `json:"gender,omitempty"` // "female" or "male"
}

// microsoft are the voices used when none is chosen and there is an Azure key.
var microsoft = map[string]string{"vi": Azure + ":vi-VN-HoaiMyNeural", "en": Azure + ":en-US-AvaNeural"}

// DefaultVoice is the one for a language ("vi", "en") when none is chosen:
// Microsoft's once there is a key for it, else the computer's.
func DefaultVoice(lang string, hasAzure bool) string {
	if v := microsoft[lang]; v != "" && hasAzure {
		return v
	}
	return Computer
}

var (
	voiceRE  = regexp.MustCompile(`^(google|azure):[a-z]{2,3}-[A-Za-z0-9-]{2,90}$`)
	langRE   = regexp.MustCompile(`^[a-z]{2,3}-[A-Za-z]{2,4}(-[A-Z]{2})?`)
	regionRE = regexp.MustCompile(`^[a-z0-9]{2,40}$`)
)

// ValidVoice reports whether v is written like a voice.
func ValidVoice(v string) bool { return v == Computer || voiceRE.MatchString(v) }

// ValidRegion reports whether r is written like an Azure region ("southeastasia").
func ValidRegion(r string) bool { return regionRE.MatchString(r) }

// Online reports whether a voice sends the words to a service.
func Online(voice string) bool { return voice != Computer }

// Account is what a service needs.
type Account struct{ Key, Region string }

// Client asks the online services. The zero value is ready.
type Client struct {
	HTTP *http.Client
	// Base replaces the address of a service, in tests.
	Base map[string]string
}

const maxSound = 16 << 20

func (c *Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 20 * time.Second}
}

func (c *Client) base(service, address string) string {
	if b := c.Base[service]; b != "" {
		return b
	}
	return address
}

func (c *Client) azure(region, path string) (string, error) {
	if !ValidRegion(region) {
		return "", ErrNoKey
	}
	return c.base(Azure, "https://"+region+".tts.speech.microsoft.com") + path, nil
}

const googleAddress = "https://texttospeech.googleapis.com"

// Sound makes text into a sound file (WAV, 16 bits), at rate percent of the usual speed.
func (c *Client) Sound(ctx context.Context, voice, text string, rate int, a Account) ([]byte, error) {
	service, name, _ := strings.Cut(voice, ":")
	if !voiceRE.MatchString(voice) {
		return nil, ErrNoVoice
	}
	if a.Key == "" {
		return nil, ErrNoKey
	}
	switch service {
	case Google:
		body, _ := json.Marshal(map[string]any{
			"input":       map[string]string{"text": text},
			"voice":       map[string]string{"languageCode": langRE.FindString(name), "name": name},
			"audioConfig": map[string]any{"audioEncoding": "LINEAR16", "sampleRateHertz": 24000, "speakingRate": float64(rate) / 100},
		})
		b, err := c.ask(ctx, "POST", c.base(Google, googleAddress)+"/v1/text:synthesize", body, map[string]string{"X-Goog-Api-Key": a.Key, "Content-Type": "application/json"})
		if err != nil {
			return nil, err
		}
		var r struct {
			AudioContent string `json:"audioContent"`
		}
		if err := json.Unmarshal(b, &r); err != nil {
			return nil, err
		}
		return sound(base64.StdEncoding.DecodeString(r.AudioContent))
	}
	u, err := c.azure(a.Region, "/cognitiveservices/v1")
	if err != nil {
		return nil, err
	}
	return sound(c.ask(ctx, "POST", u, []byte(ssml(name, text, rate)), map[string]string{
		"Ocp-Apim-Subscription-Key": a.Key, "Content-Type": "application/ssml+xml", "X-Microsoft-OutputFormat": "riff-24khz-16bit-mono-pcm"}))
}

func sound(b []byte, err error) ([]byte, error) {
	if err == nil && !bytes.HasPrefix(b, []byte("RIFF")) {
		err = errors.New("the service sent no sound")
	}
	return b, err
}

// Voices lists what a service has for the languages ("vi", "en").
func (c *Client) Voices(ctx context.Context, service string, a Account, langs []string) ([]Voice, error) {
	if a.Key == "" {
		return nil, ErrNoKey
	}
	var out []Voice
	add := func(id, name, lang, gender string) {
		v := Voice{ID: service + ":" + id, Name: name, Lang: lang, Gender: strings.ToLower(gender)}
		if voiceRE.MatchString(v.ID) && slices.ContainsFunc(langs, func(l string) bool { return strings.HasPrefix(lang, l+"-") }) {
			out = append(out, v)
		}
	}
	switch service {
	case Google:
		b, err := c.ask(ctx, "GET", c.base(Google, googleAddress)+"/v1/voices", nil, map[string]string{"X-Goog-Api-Key": a.Key})
		if err != nil {
			return nil, err
		}
		var r struct {
			Voices []struct {
				Name          string   `json:"name"`
				LanguageCodes []string `json:"languageCodes"`
				SSMLGender    string   `json:"ssmlGender"`
			} `json:"voices"`
		}
		if err := json.Unmarshal(b, &r); err != nil {
			return nil, err
		}
		for _, v := range r.Voices {
			if len(v.LanguageCodes) > 0 {
				lang := v.LanguageCodes[0]
				add(v.Name, strings.TrimPrefix(v.Name, lang+"-"), lang, v.SSMLGender)
			}
		}
	case Azure:
		u, err := c.azure(a.Region, "/cognitiveservices/voices/list")
		if err != nil {
			return nil, err
		}
		b, err := c.ask(ctx, "GET", u, nil, map[string]string{"Ocp-Apim-Subscription-Key": a.Key})
		if err != nil {
			return nil, err
		}
		var r []struct{ ShortName, LocalName, Locale, Gender string }
		if err := json.Unmarshal(b, &r); err != nil {
			return nil, err
		}
		for _, v := range r {
			add(v.ShortName, v.LocalName, v.Locale, v.Gender)
		}
	default:
		return nil, ErrNoVoice
	}
	slices.SortStableFunc(out, func(a, b Voice) int {
		return strings.Compare(a.Lang+a.Name, b.Lang+b.Name)
	})
	return out, nil
}

func (c *Client) ask(ctx context.Context, method, u string, body []byte, head map[string]string) ([]byte, error) {
	q, err := http.NewRequestWithContext(ctx, method, u, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for k, v := range head {
		q.Header.Set(k, v)
	}
	r, err := c.http().Do(q)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, maxSound))
	if err != nil {
		return nil, err
	}
	if r.StatusCode/100 != 2 {
		// Google answers 400 to a key that is not one.
		if r.StatusCode == http.StatusUnauthorized || r.StatusCode == http.StatusForbidden || bytes.Contains(b, []byte("API_KEY_INVALID")) {
			return nil, ErrKey
		}
		return nil, fmt.Errorf("the service answered %s", r.Status)
	}
	return b, nil
}

func ssml(name, text string, rate int) string {
	var t bytes.Buffer
	_ = xml.EscapeText(&t, []byte(text))
	return fmt.Sprintf(`<speak version='1.0' xmlns='http://www.w3.org/2001/10/synthesis' xml:lang='%s'><voice name='%s'><prosody rate='%+d%%'>%s</prosody></voice></speak>`,
		langRE.FindString(name), name, rate-100, t.String())
}
