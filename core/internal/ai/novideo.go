package ai

import (
	"errors"
	"strings"
)

// errNoVideo replaces the decoder's words for an input it could not open:
// that is what it says when the camera's stream gave nothing to decode.
var errNoVideo = errors.New("The camera sent no video. Check that it is online and that its picture plays in Live.")

// noVideo reports whether err is ffmpeg failing to open its input.
func noVideo(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.HasPrefix(s, "ffmpeg: ") && strings.Contains(s, "Error opening input") && strings.Contains(s, "Invalid data found")
}
