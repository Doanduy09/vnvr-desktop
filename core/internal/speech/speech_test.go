package speech

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestSay(t *testing.T) {
	const voices = "Daniel (English (UK)) en_GB    # Hello!\nLinh (Vietnamese (Vietnam)) vi_VN    # Xin chào! Tên tôi là Linh.\n"
	var got []string
	s := Speaker{OS: "darwin", Run: func(_ context.Context, in, name string, args ...string) (string, error) {
		got = append(got, name+" "+strings.Join(args, "|")+" <"+in+">")
		return voices, nil
	}}
	if err := s.Say(context.Background(), " Có\nngười [[rate 1]] ", "vi", 70); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || !strings.HasPrefix(got[1], "say -v|Linh (Vietnamese (Vietnam))|-o|") || !strings.HasSuffix(got[1], "say.aiff|-f|- <Có người  rate 1 >") ||
		!strings.HasPrefix(got[2], "afplay -v|0.70|") {
		t.Errorf("%q", got)
	}
	if err := s.Say(context.Background(), "x", "ja", 70); !errors.Is(err, ErrNoVoice) {
		t.Error(err)
	}
	s.OS, s.Run = "windows", func(_ context.Context, in, _ string, args ...string) (string, error) {
		if in != "x'; calc" || strings.Contains(strings.Join(args, " "), "calc") {
			t.Error("the text must only go through the input")
		}
		return "NOVOICE", nil
	}
	if err := s.Say(context.Background(), "x'; calc", "vi", 70); !errors.Is(err, ErrNoVoice) {
		t.Error(err)
	}
}
