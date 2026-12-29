// Package speech reads a sentence aloud on the speakers of this computer,
// with the voices the system has.
package speech

import (
	"bytes"
	"context"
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

// Say reads text in lang ("vi", "en") at volume percent, and returns when it
// has been read. Others wait their turn.
func (s *Speaker) Say(ctx context.Context, text, lang string, volume int) error {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return nil
	}
	if utf8.RuneCountInString(text) > MaxText {
		text = string([]rune(text)[:MaxText])
	}
	volume = min(max(volume, 1), 100)
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	do, system := s.Run, s.OS
	if do == nil {
		do = run
	}
	if system == "" {
		system = runtime.GOOS
	}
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
		if _, err := do(ctx, text, "say", "-v", v, "-o", file, "-f", "-"); err != nil {
			return err
		}
		_, err = do(ctx, "", "afplay", "-v", fmt.Sprintf("%.2f", float64(volume)/100), file)
		return err
	case "windows":
		out, err := do(ctx, text, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", windowsScript(lang, volume))
		if strings.Contains(out, "NOVOICE") {
			return ErrNoVoice
		}
		return err
	case "linux":
		_, err := do(ctx, text, "spd-say", "--wait", "--pipe-mode", "-l", lang, "-i", strconv.Itoa(volume*2-100))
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
func windowsScript(lang string, volume int) string {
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
$m=[System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object { $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation` + "`" + `1' } | Select-Object -First 1
$t=$m.MakeGenericMethod([Windows.Media.SpeechSynthesis.SpeechSynthesisStream]).Invoke($null,@($s.SynthesizeTextToStreamAsync($text))); $t.Wait()
$p=New-Object Media.SoundPlayer([IO.WindowsRuntimeStreamExtensions]::AsStreamForRead($t.Result)); $p.PlaySync()`
}
