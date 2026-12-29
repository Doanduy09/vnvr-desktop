package ask

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/zone"
	"github.com/vnvr-app/vnvr-desktop/core/internal/fakes"
	"github.com/vnvr-app/vnvr-desktop/core/internal/store"
)

func chatSays(content string) string {
	b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": content}}}})
	return string(b)
}

func TestChat(t *testing.T) {
	const key = "sk-very-secret"
	type reply struct {
		code int
		body string
	}
	for name, c := range map[string]struct {
		replies []reply
		want    Answer
		err     string
		refused bool
	}{
		"yes":         {replies: []reply{{200, chatSays(`{"answer":"yes","reason":"A phone\nin hand"}`)}}, want: Answer{Yes, "A phone in hand"}},
		"fenced":      {replies: []reply{{200, chatSays("```json\n{\"answer\":\"No\",\"reason\":\"\"}\n```")}}, want: Answer{No, ""}},
		"no schema":   {replies: []reply{{400, `{"error":{"message":"response_format"}}`}, {200, chatSays(`{"answer":"unsure","reason":"dark"}`)}}, want: Answer{Unsure, "dark"}},
		"prose":       {replies: []reply{{200, chatSays("I think so")}}, err: "The model did not answer in the expected form. Try another model."},
		"maybe":       {replies: []reply{{200, chatSays(`{"answer":"maybe"}`)}}, err: "The model did not answer in the expected form. Try another model."},
		"no choices":  {replies: []reply{{200, `{"choices":[]}`}}, err: "The AI provider gave no answer."},
		"html":        {replies: []reply{{200, `<html>`}}, err: "The AI provider gave no answer."},
		"bad key":     {replies: []reply{{401, `{"error":{"message":"Incorrect key ` + key + `"}}`}}, err: "The AI provider refused: 401 Incorrect key …", refused: true},
		"gemini list": {replies: []reply{{403, `[{"error":{"message":"denied"}}]`}}, err: "The AI provider refused: 403 denied", refused: true},
		"busy":        {replies: []reply{{429, `{"error":{"message":"slow down"}}`}}, err: "The AI provider refused: 429 slow down"},
		"redirect":    {replies: []reply{{302, ``}}, err: "The AI provider refused: 302"},
	} {
		t.Run(name, func(t *testing.T) {
			n := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
				if q.URL.Path != "/v1/chat/completions" || q.Header.Get("Authorization") != "Bearer "+key {
					t.Errorf("%s %v", q.URL, q.Header)
				}
				b, _ := io.ReadAll(q.Body)
				if has := bytes.Contains(b, []byte("json_schema")); has != (n == 0) {
					t.Errorf("try %d: schema %v", n, has)
				}
				if !bytes.Contains(b, []byte(base64.StdEncoding.EncodeToString([]byte("JPEG")))) || !bytes.Contains(b, []byte("a phone?")) {
					t.Error("no picture or question")
				}
				r := c.replies[min(n, len(c.replies)-1)]
				n++
				w.Header().Set("Location", "https://evil.example/")
				w.WriteHeader(r.code)
				io.WriteString(w, r.body)
			}))
			defer srv.Close()
			got, err := (&Client{}).Ask(context.Background(), Service{Kind: KindCustom, URL: srv.URL + "/v1", Model: "m"}, key, []byte("JPEG"), "a phone?")
			if c.err == "" && (err != nil || got != c.want) || c.err != "" && (err == nil || err.Error() != c.err) {
				t.Fatalf("got %+v %v", got, err)
			}
			var r Refused
			if errors.As(err, &r) != c.refused {
				t.Errorf("refused: %v", err)
			}
		})
	}
}

func TestClaude(t *testing.T) {
	const key = "sk-ant-secret"
	says := func(stop, text string) string {
		b, _ := json.Marshal(map[string]any{"type": "message", "stop_reason": stop, "content": []any{
			map[string]any{"type": "thinking", "thinking": "", "signature": "x"}, map[string]any{"type": "text", "text": text}}})
		return string(b)
	}
	const yes = `{"answer":"yes","reason":"A phone in hand"}`
	for name, c := range map[string]struct {
		code []int
		body []string
		want Answer
		err  string
		tell bool // no use trying again
	}{
		"yes":       {[]int{200}, []string{says("end_turn", yes)}, Answer{Yes, "A phone in hand"}, "", false},
		"old model": {[]int{400, 200}, []string{`{"type":"error","error":{"type":"invalid_request_error","message":"effort"}}`, says("end_turn", yes)}, Answer{Yes, "A phone in hand"}, "", false},
		"declined":  {[]int{200}, []string{`{"stop_reason":"refusal","content":[]}`}, Answer{}, "The model declined to look at this picture.", false},
		"cut":       {[]int{200}, []string{says("max_tokens", yes)}, Answer{}, "The model did not answer in the expected form. Try another model.", false},
		"schema":    {[]int{200}, []string{says("schema_enforcement_failed", yes)}, Answer{}, "The model did not answer in the expected form. Try another model.", false},
		"bad key":   {[]int{401}, []string{`{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key ` + key + `"}}`}, Answer{}, "The AI provider refused: 401 invalid x-api-key …", true},
		"busy":      {[]int{529}, []string{`{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`}, Answer{}, "The AI provider refused: 529 Overloaded", false},
	} {
		t.Run(name, func(t *testing.T) {
			n := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
				var b struct {
					Model     string
					MaxTokens int `json:"max_tokens"`
					Messages  []struct {
						Content []struct {
							Type   string
							Text   string
							Source struct{ Type, Data string }
						}
					}
					Output json.RawMessage `json:"output_config"`
				}
				if err := json.NewDecoder(q.Body).Decode(&b); err != nil {
					t.Error(err)
				}
				if q.URL.Path != "/messages" || q.Header.Get("X-Api-Key") != key || q.Header.Get("Anthropic-Version") == "" || q.Header.Get("Authorization") != "" {
					t.Errorf("%s %v", q.URL, q.Header)
				}
				if b.Model != "m" || b.MaxTokens < 1024 || len(b.Messages) != 1 || len(b.Messages[0].Content) != 2 || (b.Output != nil) != (n == 0) {
					t.Errorf("try %d: %+v", n, b)
				} else if p, x := b.Messages[0].Content[0], b.Messages[0].Content[1]; p.Type != "image" || p.Source.Data != base64.StdEncoding.EncodeToString([]byte("JPEG")) || x.Text != "a phone?" {
					t.Errorf("content %+v", b.Messages[0].Content)
				}
				w.WriteHeader(c.code[min(n, len(c.code)-1)])
				io.WriteString(w, c.body[min(n, len(c.body)-1)])
				n++
			}))
			defer srv.Close()
			got, err := (&Client{Base: map[string]string{KindClaude: srv.URL}}).Ask(context.Background(), Service{Kind: KindClaude, Model: "m"}, key, []byte("JPEG"), "a phone?")
			if got != c.want || (err == nil) != (c.err == "") || err != nil && err.Error() != c.err {
				t.Fatalf("%+v %v", got, err)
			}
			if tell := errors.As(err, new(Refused)); tell != c.tell {
				t.Fatalf("refused %v", tell)
			}
		})
	}
}

func TestVision(t *testing.T) {
	body := `{"responses":[{"localizedObjectAnnotations":[{"name":"Person","score":0.9},{"name":"Dog","score":0.81},{"name":"Cat","score":0.3}]}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.URL.Path != "/images:annotate" || q.URL.RawQuery != "" || q.Header.Get("X-Goog-Api-Key") != "k" {
			t.Errorf("%s %v", q.URL, q.Header)
		}
		io.WriteString(w, body)
	}))
	defer srv.Close()
	c := &Client{Base: map[string]string{KindVision: srv.URL}}
	for q, want := range map[string]Answer{"dog, cat": {Yes, "Dog 81%"}, "Cat": {No, ""}, "Bird": {No, ""}} {
		if got, err := c.Ask(context.Background(), Service{Kind: KindVision}, "k", []byte("J"), q); err != nil || got != want {
			t.Errorf("%s: %+v %v", q, got, err)
		}
	}
	body = `{"responses":[{"error":{"message":"Bad image"}}]}`
	if _, err := c.Ask(context.Background(), Service{Kind: KindVision}, "k", []byte("J"), "Dog"); err == nil || err.Error() != "The AI provider refused: Bad image" {
		t.Error(err)
	}
}

func TestDecision(t *testing.T) {
	const key = "AIza-secret"
	for name, c := range map[string]struct {
		code int
		body string
		want Answer
		err  string
		tell bool // no use trying again
	}{
		"yes":      {200, `{"answers":{"q":{"type":"noul","noul":0.97,"confidence":0.97}}}`, Answer{Yes, "97%"}, "", false},
		"no":       {200, `{"answers":{"q":{"type":"noul","noul":0,"confidence":1}}}`, Answer{No, "100%"}, "", false},
		"unsure":   {200, `{"answers":{"q":{"type":"noul","noul":0.55,"confidence":0.55}}}`, Answer{Unsure, ""}, "", false},
		"blocked":  {200, `{"prompt_feedback":{"block_reason":"image_safety"}}`, Answer{}, declined, false},
		"blocked4": {400, `{"error":{"code":"safety","message":"no"}}`, Answer{}, declined, false},
		"empty":    {200, `{"answers":{}}`, Answer{}, "The AI provider gave no answer.", false},
		"odd":      {200, `{"answers":{"q":{"noul":7}}}`, Answer{}, "The AI provider gave no answer.", false},
		"bad key":  {400, `{"error":{"code":400,"message":"API key not valid ` + key + `"}}`, Answer{}, "The AI provider refused: 400 API key not valid …", true},
		"busy":     {429, `{"error":{"code":429,"message":"quota"}}`, Answer{}, "The AI provider refused: 429 quota", false},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
				var b struct {
					Model string
					Input []struct {
						Type, Data string
						Mime       string `json:"mime_type"`
					}
					Questions map[string]struct{ Type, Instructions string }
				}
				if err := json.NewDecoder(q.Body).Decode(&b); err != nil {
					t.Error(err)
				}
				if q.URL.Path != "/decisions" || q.URL.RawQuery != "" || q.Header.Get("X-Goog-Api-Key") != key {
					t.Errorf("%s %v", q.URL, q.Header)
				}
				if b.Model != "m" || len(b.Input) != 1 || b.Input[0].Type != "image" || b.Input[0].Mime != "image/jpeg" || b.Input[0].Data != base64.StdEncoding.EncodeToString([]byte("JPEG")) ||
					b.Questions["q"].Type != "noul" || !strings.HasSuffix(b.Questions["q"].Instructions, "a phone?") {
					t.Errorf("%+v", b)
				}
				w.WriteHeader(c.code)
				io.WriteString(w, c.body)
			}))
			defer srv.Close()
			got, err := (&Client{Base: map[string]string{KindDecision: srv.URL}}).Ask(context.Background(), Service{Kind: KindDecision, Model: "m"}, key, []byte("JPEG"), "a phone?")
			if c.err == "" && (err != nil || got != c.want) || c.err != "" && (err == nil || err.Error() != c.err) {
				t.Fatalf("got %+v %v", got, err)
			}
			var r Refused
			if errors.As(err, &r) != c.tell {
				t.Errorf("refused: %v", err)
			}
		})
	}
}

func TestServiceNormalize(t *testing.T) {
	ok := Service{Kind: KindCustom, Name: "n", Model: "m", DailyMax: 10}
	for link, good := range map[string]bool{"https://ai.example.com/v1": true, "http://192.168.1.5:11434/v1/": true, "http://127.0.0.1:1234/v1": true, "http://localhost:1234/v1/chat/completions": true,
		"http://example.com/v1": false, "http://8.8.8.8/v1": false, "": false, "ftp://x": false, "https://u:p@example.com": false, "https://example.com/v1?key=1": false} {
		s := ok
		s.URL = link
		if err := s.Normalize(); (err == nil) != good {
			t.Errorf("%s: %v", link, err)
		}
	}
	for _, s := range []Service{{Kind: "x", Name: "n", Model: "m", DailyMax: 1}, {Kind: KindOpenAI, Name: "n", DailyMax: 1}, {Kind: KindOpenAI, Model: "m", DailyMax: 1}, {Kind: KindOpenAI, Name: "n", Model: "m"}} {
		if s.Normalize() == nil {
			t.Errorf("%+v accepted", s)
		}
	}
}

func TestPrepare(t *testing.T) {
	var b bytes.Buffer
	jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2560, 1440)), nil)
	size := func(z *zone.Zone) (int, int) {
		out, err := Prepare(b.Bytes(), z)
		if err != nil {
			t.Fatal(err)
		}
		c, _ := jpeg.DecodeConfig(bytes.NewReader(out))
		return c.Width, c.Height
	}
	if w, h := size(nil); w != 1280 || h != 720 {
		t.Errorf("%dx%d", w, h)
	}
	var z zone.Zone
	json.Unmarshal([]byte(`{"id":"a","points":[{"x":0.1,"y":0.1},{"x":0.3,"y":0.1},{"x":0.3,"y":0.5}]}`), &z)
	if len(z.Points) != 3 {
		t.Fatalf("%+v", z)
	}
	if w, h := size(&z); w < 660 || w > 670 || h < 655 || h > 670 {
		t.Errorf("zone %dx%d", w, h)
	}
	if _, err := Prepare([]byte("x"), nil); err == nil {
		t.Error("accepted")
	}
}

// bench runs a Runner with a service whose answer a test sets.
type bench struct {
	*Runner
	mu     sync.Mutex
	answer string
	code   int
	asked  atomic.Int64
	clock  atomic.Int64
	paused atomic.Bool
	off    atomic.Bool
	gone   atomic.Bool
	noZone atomic.Bool
	begun  atomic.Int64
	ended  atomic.Int64
	vault  *fakes.MemVault
}

func (b *bench) say(code int, answer string) {
	b.mu.Lock()
	b.code, b.answer = code, answer
	b.mu.Unlock()
}

// tick moves the clock and lets what is due finish.
func (b *bench) tick(d time.Duration) {
	b.clock.Add(int64(d))
	b.pass(context.Background())
	b.wg.Wait()
	b.pass(context.Background())
	b.wg.Wait()
}

func newBench(t *testing.T) *bench {
	t.Helper()
	b := &bench{vault: fakes.NewMemVault(), answer: "no", code: 200}
	b.clock.Store(time.Date(2027, 1, 4, 10, 0, 0, 0, time.Local).UnixNano())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		b.asked.Add(1)
		b.mu.Lock()
		defer b.mu.Unlock()
		w.WriteHeader(b.code)
		io.WriteString(w, chatSays(`{"answer":"`+b.answer+`","reason":"r"}`))
	}))
	t.Cleanup(srv.Close)
	st, err := store.OpenSQLite(context.Background(), filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	b.Runner = New(Options{Store: st, Vault: b.vault, Client: &Client{Base: map[string]string{KindOpenAI: srv.URL, KindGemini: srv.URL}},
		Now:    func() time.Time { return time.Unix(0, b.clock.Load()) },
		Exists: func(context.Context, string, int) bool { return !b.gone.Load() },
		Grab: func(context.Context, string, int) ([]byte, error) {
			if b.gone.Load() {
				return nil, ErrGone
			}
			return TestPicture(), nil
		},
		Zone:   func(context.Context, string, int, string) (zone.Zone, bool) { return zone.Zone{}, !b.noZone.Load() },
		Paused: func(context.Context) bool { return b.paused.Load() },
		On:     func(context.Context, string, int) bool { return !b.off.Load() },
		Begin:  func(context.Context, Check, []byte, time.Time) int64 { return b.begun.Add(1) },
		End:    func(context.Context, int64, time.Time) { b.ended.Add(1) }})
	return b
}

func (b *bench) setup(t *testing.T, daily int, c Check) {
	t.Helper()
	ctx := context.Background()
	s, err := b.PutService(ctx, Service{Kind: KindOpenAI, Name: "AI", Model: "m", DailyMax: daily}, "key-1")
	if err != nil {
		t.Fatal(err)
	}
	c.ID, c.Service, c.Name, c.Question, c.Enabled = "c1", s.ID, "Phone", "Is someone on the phone?", true
	if c.Every == 0 {
		c.Every = 60
	}
	if err := b.PutChecks(ctx, "dev", 1, []Check{c}); err != nil {
		t.Fatal(err)
	}
	b.asked.Store(0)
}

func (b *bench) state() State {
	m, _ := b.States()
	cs, _ := b.Checks(context.Background())
	return StateOf(m, cs[0])
}

func TestRunnerEvents(t *testing.T) {
	b := newBench(t)
	b.setup(t, 100, Check{})
	b.tick(0)
	b.tick(30 * time.Second) // not due
	if b.asked.Load() != 1 || b.begun.Load() != 0 || b.state().Answer != No {
		t.Fatalf("asked %d begun %d %+v", b.asked.Load(), b.begun.Load(), b.state())
	}
	b.say(200, "yes")
	b.tick(time.Minute)
	b.tick(time.Minute) // still yes: the same event
	b.say(200, "unsure")
	b.tick(time.Minute)
	if b.begun.Load() != 1 || b.ended.Load() != 0 {
		t.Fatalf("begun %d ended %d", b.begun.Load(), b.ended.Load())
	}
	b.say(200, "no")
	b.tick(time.Minute)
	if b.ended.Load() != 1 {
		t.Fatal("event stays open")
	}
	// Pausing AI ends an event and sends nothing.
	b.say(200, "yes")
	b.tick(time.Minute)
	n := b.asked.Load()
	b.paused.Store(true)
	b.tick(time.Hour)
	if b.ended.Load() != 2 || b.asked.Load() != n {
		t.Fatalf("paused: ended %d asked %d", b.ended.Load(), b.asked.Load()-n)
	}
	// Removing the check stops it.
	b.paused.Store(false)
	b.PutChecks(context.Background(), "dev", 1, nil)
	b.tick(time.Hour)
	if b.asked.Load() != n {
		t.Fatal("a removed check still asks")
	}
}

func TestRunnerLimitAndSchedule(t *testing.T) {
	b := newBench(t)
	b.setup(t, 2, Check{})
	for range 5 {
		b.tick(time.Minute)
	}
	if b.asked.Load() != 2 || !strings.HasPrefix(b.state().Error, "Today's limit") {
		t.Fatalf("asked %d %+v", b.asked.Load(), b.state())
	}
	b.tick(24 * time.Hour)
	if b.asked.Load() != 3 {
		t.Fatalf("next day: %d", b.asked.Load())
	}

	never := strings.Repeat("-", 168)
	b = newBench(t)
	b.setup(t, 10, Check{Schedule: never})
	b.tick(time.Hour)
	if b.asked.Load() != 0 {
		t.Fatal("asked outside its hours")
	}
}

func TestRunnerErrors(t *testing.T) {
	b := newBench(t)
	b.setup(t, 1000, Check{})
	b.say(500, "")
	b.tick(0)
	b.tick(time.Minute)
	n := b.asked.Load()
	b.tick(time.Minute) // waits twice as long now
	if b.asked.Load() != n || b.state().Error == "" {
		t.Fatalf("no back-off: %d %+v", b.asked.Load()-n, b.state())
	}
	b.say(200, "no")
	b.tick(time.Hour)
	if s := b.state(); s.Error != "" || s.Answer != No {
		t.Fatalf("%+v", s)
	}
	// A refused key is tried once an hour, and at once after a new key.
	b.say(401, "")
	b.tick(time.Minute)
	n = b.asked.Load()
	b.tick(30 * time.Minute)
	if b.asked.Load() != n {
		t.Fatal("keeps sending with a refused key")
	}
	b.say(200, "no")
	ss, _ := b.Services(context.Background())
	if _, err := b.PutService(context.Background(), ss[0], "key-2"); err != nil {
		t.Fatal(err)
	}
	b.tick(time.Second)
	if b.state().Error != "" {
		t.Fatalf("%+v", b.state())
	}
}

func TestZoneGone(t *testing.T) {
	b := newBench(t)
	b.noZone.Store(true)
	b.setup(t, 10, Check{Zone: "z1"})
	b.tick(time.Minute)
	if b.asked.Load() != 0 || b.state().Error != "The zone of this check is gone. Nothing is sent." {
		t.Fatalf("asked %d %+v", b.asked.Load(), b.state())
	}
}

func TestServices(t *testing.T) {
	ctx := context.Background()
	b := newBench(t)
	s := Service{Kind: KindOpenAI, Name: "AI", Model: "m", DailyMax: 10}
	if _, err := b.PutService(ctx, s, ""); err == nil {
		t.Fatal("no key accepted")
	}
	b.say(401, "")
	if _, err := b.PutService(ctx, s, "bad"); err == nil {
		t.Fatal("a refused key was stored")
	}
	if l, _ := b.Services(ctx); len(l) != 0 {
		t.Fatalf("%+v", l)
	}
	b.say(200, "yes")
	b.setup(t, 10, Check{})
	l, _ := b.Services(ctx)
	// Another kind of service never gets this one's key.
	x := l[0]
	x.Kind = KindGemini
	if _, err := b.PutService(ctx, x, ""); err == nil || err.Error() != "Enter the provider's API key." {
		t.Fatal(err)
	}
	x = l[0]
	x.DailyMax = 5
	if _, err := b.PutService(ctx, x, ""); err != nil {
		t.Fatal(err)
	}
	if err := b.RemoveService(ctx, x.ID); err == nil {
		t.Fatal("removed while in use")
	}
	b.gone.Store(true) // the camera was removed: it does not hold it
	if err := b.RemoveService(ctx, x.ID); err != nil {
		t.Fatal(err)
	}
	if b.HasKey(x.ID) {
		t.Fatal("key left behind")
	}
	if cs, _ := b.Checks(ctx); len(cs) != 0 {
		t.Fatalf("%+v", cs)
	}
}

func TestStopEndsEvents(t *testing.T) {
	b := newBench(t)
	b.setup(t, 10, Check{})
	b.say(200, "yes")
	b.o.Tick = 5 * time.Millisecond
	b.Start(context.Background())
	for i := 0; b.begun.Load() == 0 && i < 400; i++ {
		time.Sleep(5 * time.Millisecond)
	}
	b.Stop()
	if b.begun.Load() != 1 || b.ended.Load() != 1 {
		t.Fatalf("begun %d ended %d", b.begun.Load(), b.ended.Load())
	}
}

// With AI off on the camera nothing is asked and an open event ends.
func TestCameraOff(t *testing.T) {
	b := newBench(t)
	b.setup(t, 100, Check{})
	b.answer = "yes"
	b.tick(time.Minute)
	if b.asked.Load() != 1 || b.begun.Load() != 1 {
		t.Fatalf("asked %d begun %d", b.asked.Load(), b.begun.Load())
	}
	b.off.Store(true)
	b.tick(time.Hour)
	if b.asked.Load() != 1 || b.ended.Load() != 1 {
		t.Fatalf("off: asked %d ended %d", b.asked.Load(), b.ended.Load())
	}
	b.off.Store(false)
	b.tick(time.Minute)
	if b.asked.Load() != 2 {
		t.Fatalf("on again: asked %d", b.asked.Load())
	}
}
