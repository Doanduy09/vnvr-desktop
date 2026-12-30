// Package speech reads a sentence aloud on the speakers of this computer,
// with the voices the system has or those of an online service.
package speech

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// MaxText is the longest sentence, in characters.
const MaxText = 500

var (
	// ErrNoVoice: no voice on this computer reads the language.
	ErrNoVoice = errors.New("no voice for this language on this computer")
	// ErrUnsupported: this system has no reader VNVR can use.
	ErrUnsupported = errors.New("this computer cannot read text aloud")
)

// Speaker reads one sentence at a time. The zero value is ready.
type Speaker struct {
	mu sync.Mutex
	// Run is replaced in tests: it runs a program with input, and gives
	// what it printed.
	Run func(ctx context.Context, input string, name string, args ...string) (string, error)
	// OS is runtime.GOOS when empty.
	OS string
	// Client asks the online services; Account gives what one needs.
	Client  Client
	Account func(service string) Account

	// The last sentences, so an alarm said again needs no service.
	cacheMu sync.Mutex
	cache   map[string][]byte
	order   []string
}

// Say is one sentence to read.
type Say struct {
	Text   string
	Lang   string // of the computer's voice: "vi", "en"
	Voice  string // "service:name"; empty: Computer
	Rate   int    // percent of the usual speed, 50 to 200; 0: 100
	Volume int    // percent
}

// maxCached sentences are kept in memory.
const maxCached = 24

func (s *Speaker) sound(ctx context.Context, y Say) ([]byte, error) {
	k := fmt.Sprintf("%s|%d|%s", y.Voice, y.Rate, y.Text)
	s.cacheMu.Lock()
	b := s.cache[k]
	s.cacheMu.Unlock()
	if b != nil {
		return b, nil
	}
	service, _, _ := strings.Cut(y.Voice, ":")
	var a Account
	if s.Account != nil {
		a = s.Account(service)
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	b, err := s.Client.Sound(ctx, y.Voice, y.Text, y.Rate, a)
	if err != nil {
		return nil, err
	}
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	if s.cache == nil {
		s.cache = map[string][]byte{}
	}
	if s.cache[k] == nil {
		s.order = append(s.order, k)
	}
	s.cache[k] = b
	for len(s.order) > maxCached {
		delete(s.cache, s.order[0])
		s.order = s.order[1:]
	}
	return b, nil
}

func run(ctx context.Context, input, name string, args ...string) (string, error) {
	c := exec.CommandContext(ctx, name, args...)
	hide(c)
	c.Stdin = strings.NewReader(input)
	var out, bad bytes.Buffer
	c.Stdout, c.Stderr = &out, &bad
	err := c.Run()
	if errors.Is(err, exec.ErrNotFound) {
		return "", ErrUnsupported
	}
	if err != nil {
		return out.String(), fmt.Errorf("%w: %s", err, strings.TrimSpace(bad.String()))
	}
	return out.String(), nil
}

// Say reads y aloud and returns when it has been read. Others wait their
// turn. When the online voice cannot be had, the computer's own reads it, and
// instead says why.
func (s *Speaker) Say(ctx context.Context, y Say) (instead, err error) {
	y.Text = strings.Join(strings.Fields(y.Text), " ")
	if y.Text == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(y.Text) > MaxText {
		y.Text = string([]rune(y.Text)[:MaxText])
	}
	y.Volume = min(max(y.Volume, 1), 100)
	if y.Rate == 0 {
		y.Rate = 100
	}
	y.Rate = min(max(y.Rate, 50), 200)
	do, system := s.Run, s.OS
	if do == nil {
		do = run
	}
	if system == "" {
		system = runtime.GOOS
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if y.Voice != "" && y.Voice != Computer {
		var b []byte
		if b, instead = s.sound(ctx, y); instead == nil {
			s.mu.Lock()
			defer s.mu.Unlock()
			if instead = s.play(ctx, do, system, b, y.Volume); instead == nil {
				return nil, nil
			}
			return instead, own(ctx, do, system, y)
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return instead, own(ctx, do, system, y)
}

type runner func(ctx context.Context, input string, name string, args ...string) (string, error)

// play plays a WAV file.
func (s *Speaker) play(ctx context.Context, do runner, system string, sound []byte, volume int) error {
	dir, err := os.MkdirTemp("", "vnvr-say")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "say.wav")
	if err := os.WriteFile(file, quieter(sound, volume), 0o600); err != nil {
		return err
	}
	switch system {
	case "darwin":
		_, err = do(ctx, "", "afplay", file)
		return err
	case "windows":
		_, err = do(ctx, file, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", `$ErrorActionPreference='Stop'
$in=New-Object IO.StreamReader([Console]::OpenStandardInput(),[Text.Encoding]::UTF8); $file=$in.ReadToEnd()
$p=New-Object Media.SoundPlayer($file); $p.PlaySync()`)
		return err
	case "linux":
		for _, p := range []string{"paplay", "aplay"} {
			if _, err = do(ctx, "", p, file); !errors.Is(err, ErrUnsupported) {
				return err
			}
		}
		return err
	}
	return ErrUnsupported
}

// quieter is a 16-bit WAV at volume percent.
func quieter(wav []byte, volume int) []byte {
	i := bytes.Index(wav, []byte("data"))
	if volume >= 100 || i < 0 || i+8 > len(wav) {
		return wav
	}
	out := bytes.Clone(wav)
	for d := out[i+8:]; len(d) >= 2; d = d[2:] {
		binary.LittleEndian.PutUint16(d, uint16(int16(int(int16(binary.LittleEndian.Uint16(d)))*volume/100)))
	}
	return out
}

// own reads y with a voice of the system.
func own(ctx context.Context, do runner, system string, y Say) error {
	text, lang, volume := y.Text, y.Lang, y.Volume
	switch system {
	case "darwin":
		voices, err := do(ctx, "", "say", "-v", "?")
		if err != nil {
			return err
		}
		v := macVoice(voices, lang)
		if v == "" {
			return ErrNoVoice
		}
		// [[ ]] are commands to the reader.
		text = strings.NewReplacer("[[", " ", "]]", " ").Replace(text)
		// Some voices (the Vietnamese one) ignore the reader's own volume
		// command, so the sentence is made into a sound first.
		dir, err := os.MkdirTemp("", "vnvr-say")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		file := filepath.Join(dir, "say.aiff")
		if _, err := do(ctx, text, "say", "-v", v, "-r", strconv.Itoa(175*y.Rate/100), "-o", file, "-f", "-"); err != nil {
			return err
		}
		_, err = do(ctx, "", "afplay", "-v", fmt.Sprintf("%.2f", float64(volume)/100), file)
		return err
	case "windows":
		out, err := do(ctx, text, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", windowsScript(lang, volume, y.Rate))
		if strings.Contains(out, "NOVOICE") {
			return ErrNoVoice
		}
		return err
	case "linux":
		_, err := do(ctx, text, "spd-say", "--wait", "--pipe-mode", "-l", lang, "-i", strconv.Itoa(volume*2-100), "-r", strconv.Itoa(min(y.Rate-100, 100)))
		return err
	}
	return ErrUnsupported
}

// macVoice picks a voice from the lines of `say -v ?`:
// "Linh (Enhanced)     vi_VN    # Xin chào!".
func macVoice(list, lang string) string {
	for _, l := range strings.Split(list, "\n") {
		l, _, _ = strings.Cut(l, "#")
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		tag := f[len(f)-1]
		if tag == lang || strings.HasPrefix(tag, lang+"_") || strings.HasPrefix(tag, lang+"-") {
			return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(l), tag))
		}
	}
	return ""
}

// windowsScript reads the sentence from its input. The Vietnamese voice of
// Windows is one of the newer kind, which only the WinRT reader sees.
func windowsScript(lang string, volume, rate int) string {
	if lang != "vi" {
		lang = "en"
	}
	return `$ErrorActionPreference='Stop'
$in=New-Object IO.StreamReader([Console]::OpenStandardInput(),[Text.Encoding]::UTF8); $text=$in.ReadToEnd()
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$null=[Windows.Media.SpeechSynthesis.SpeechSynthesizer,Windows.Media.SpeechSynthesis,ContentType=WindowsRuntime]
$null=[Windows.Media.SpeechSynthesis.SpeechSynthesisStream,Windows.Media.SpeechSynthesis,ContentType=WindowsRuntime]
$v=[Windows.Media.SpeechSynthesis.SpeechSynthesizer]::AllVoices | Where-Object { $_.Language -like '` + lang + `*' } | Select-Object -First 1
if(-not $v){ 'NOVOICE'; exit 0 }
$s=New-Object Windows.Media.SpeechSynthesis.SpeechSynthesizer; $s.Voice=$v
try { $s.Options.AudioVolume=` + fmt.Sprintf("%.2f", float64(volume)/100) + ` } catch {}
try { $s.Options.SpeakingRate=` + fmt.Sprintf("%.2f", float64(rate)/100) + ` } catch {}
$m=[System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object { $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation` + "`" + `1' } | Select-Object -First 1
$t=$m.MakeGenericMethod([Windows.Media.SpeechSynthesis.SpeechSynthesisStream]).Invoke($null,@($s.SynthesizeTextToStreamAsync($text))); $t.Wait()
$p=New-Object Media.SoundPlayer([IO.WindowsRuntimeStreamExtensions]::AsStreamForRead($t.Result)); $p.PlaySync()`
}
