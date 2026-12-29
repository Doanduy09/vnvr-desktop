package speech

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

const macVoices = "Daniel (English (UK)) en_GB    # Hello!\nLinh (Vietnamese (Vietnam)) vi_VN    # Xin chào! Tên tôi là Linh.\n"

func TestSay(t *testing.T) {
	var got []string
	s := Speaker{OS: "darwin", Run: func(_ context.Context, in, name string, args ...string) (string, error) {
		got = append(got, name+" "+strings.Join(args, "|")+" <"+in+">")
		return macVoices, nil
	}}
	if _, err := s.Say(context.Background(), Say{Text: " Có\nngười [[rate 1]] ", Lang: "vi", Volume: 70, Rate: 120}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || !strings.HasPrefix(got[1], "say -v|Linh (Vietnamese (Vietnam))|-r|210|-o|") || !strings.HasSuffix(got[1], "say.aiff|-f|- <Có người  rate 1 >") ||
		!strings.HasPrefix(got[2], "afplay -v|0.70|") {
		t.Errorf("%q", got)
	}
	if _, err := s.Say(context.Background(), Say{Text: "x", Lang: "ja", Volume: 70}); !errors.Is(err, ErrNoVoice) {
		t.Error(err)
	}
	s.OS, s.Run = "windows", func(_ context.Context, in, _ string, args ...string) (string, error) {
		if in != "x'; calc" || strings.Contains(strings.Join(args, " "), "calc") {
			t.Error("the text must only go through the input")
		}
		return "NOVOICE", nil
	}
	if _, err := s.Say(context.Background(), Say{Text: "x'; calc", Lang: "vi", Volume: 70}); !errors.Is(err, ErrNoVoice) {
		t.Error(err)
	}
}

const wav = "RIFF....data\x04\x00\x00\x00\x64\x00\x9c\xff" // 100, -100

// service plays Azure and Google.
func service(t *testing.T, asked *int) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		key := q.Header.Get("Ocp-Apim-Subscription-Key") + q.Header.Get("X-Goog-Api-Key")
		if key != "good" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		b, _ := io.ReadAll(q.Body)
		switch q.URL.Path {
		case "/cognitiveservices/v1":
			*asked++
			if !strings.Contains(string(b), "<voice name='vi-VN-HoaiMyNeural'><prosody rate='+20%'>a &lt;b&gt; &amp; c</prosody>") {
				t.Errorf("%s", b)
			}
			w.Write([]byte(wav))
		case "/cognitiveservices/voices/list":
			io.WriteString(w, `[{"ShortName":"vi-VN-NamMinhNeural","LocalName":"Nam Minh","Locale":"vi-VN","Gender":"Male"},{"ShortName":"ja-JP-X","LocalName":"X","Locale":"ja-JP","Gender":"Male"},{"ShortName":"en-US-A' b","LocalName":"X","Locale":"en-US","Gender":"Male"}]`)
		case "/v1/voices":
			io.WriteString(w, `{"voices":[{"name":"vi-VN-Chirp3-HD-Aoede","languageCodes":["vi-VN"],"ssmlGender":"FEMALE"}]}`)
		case "/v1/text:synthesize":
			var p struct {
				Voice       struct{ LanguageCode, Name string }
				AudioConfig struct{ SpeakingRate float64 }
			}
			json.Unmarshal(b, &p)
			if p.Voice.LanguageCode != "vi-VN" || p.Voice.Name != "vi-VN-Chirp3-HD-Aoede" || p.AudioConfig.SpeakingRate != 1.2 {
				t.Errorf("%s", b)
			}
			json.NewEncoder(w).Encode(map[string]string{"audioContent": base64.StdEncoding.EncodeToString([]byte(wav))})
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestOnline(t *testing.T) {
	asked := 0
	srv := service(t, &asked)
	key := "good"
	var got []string
	s := Speaker{OS: "darwin", Client: Client{Base: map[string]string{Azure: srv.URL, Google: srv.URL}},
		Account: func(string) Account { return Account{Key: key, Region: "southeastasia"} },
		Run: func(_ context.Context, _, name string, args ...string) (string, error) {
			if f := args[len(args)-1]; strings.HasSuffix(f, "say.wav") {
				if b, _ := os.ReadFile(f); string(b) != "RIFF....data\x04\x00\x00\x00\x32\x00\xce\xff" { // half of it
					t.Errorf("%q", b)
				}
			}
			got = append(got, name)
			return macVoices, nil
		}}
	y := Say{Text: "a <b> & c", Lang: "vi", Voice: Azure + ":vi-VN-HoaiMyNeural", Rate: 120, Volume: 50}
	for range 2 { // the second time from memory
		if instead, err := s.Say(context.Background(), y); err != nil || instead != nil {
			t.Fatal(instead, err)
		}
	}
	if asked != 1 || strings.Join(got, " ") != "afplay afplay" {
		t.Errorf("asked %d, ran %q", asked, got)
	}
	y.Voice = Google + ":vi-VN-Chirp3-HD-Aoede"
	if instead, err := s.Say(context.Background(), y); err != nil || instead != nil {
		t.Fatal(instead, err)
	}
	// A refused key: the computer reads it, and says why.
	got, key, y.Text = nil, "bad", "other"
	if instead, err := s.Say(context.Background(), y); err != nil || !errors.Is(instead, ErrKey) || strings.Join(got, " ") != "say say afplay" {
		t.Errorf("%v %v %q", instead, err, got)
	}
	got, key, s.OS = nil, "good", "windows"
	y.Text, y.Voice = "a <b> & c", Azure+":vi-VN-HoaiMyNeural"
	if instead, err := s.Say(context.Background(), y); err != nil || instead != nil || strings.Join(got, " ") != "powershell.exe" {
		t.Errorf("%v %v %q", instead, err, got)
	}
}

func TestVoices(t *testing.T) {
	n := 0
	srv := service(t, &n)
	c := Client{Base: map[string]string{Azure: srv.URL, Google: srv.URL}}
	a := Account{Key: "good", Region: "eastasia"}
	l, err := c.Voices(context.Background(), Azure, a, []string{"vi", "en"})
	if err != nil || len(l) != 1 || l[0] != (Voice{"azure:vi-VN-NamMinhNeural", "Nam Minh", "vi-VN", "male"}) {
		t.Errorf("%+v %v", l, err)
	}
	l, err = c.Voices(context.Background(), Google, a, []string{"vi"})
	if err != nil || len(l) != 1 || l[0].Name != "Chirp3-HD-Aoede" || !ValidVoice(l[0].ID) {
		t.Errorf("%+v %v", l, err)
	}
	if _, err := c.Voices(context.Background(), Azure, Account{Key: "bad", Region: "eastasia"}, nil); !errors.Is(err, ErrKey) {
		t.Error(err)
	}
	if _, err := c.Voices(context.Background(), Azure, Account{Key: "good", Region: "evil.example/"}, nil); !errors.Is(err, ErrNoKey) {
		t.Error(err)
	}
	if ValidVoice("azure:vi-VN-X'/><a") || ValidVoice("edge:vi-VN-X") || DefaultVoice("vi", false) != Computer || DefaultVoice("vi", true) != "azure:vi-VN-HoaiMyNeural" {
		t.Error("voices")
	}
}
