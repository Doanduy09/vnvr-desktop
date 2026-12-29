package ai

import (
	"errors"
	"testing"
)

func TestNoVideo(t *testing.T) {
	// As ffmpeg reports an empty pipe (Windows).
	empty := errors.New("ffmpeg: exit status 0xbebbb1b7: [in#0 @ 000001d] Error opening input: Invalid data found when processing input\nError opening input file pipe:0.")
	if !noVideo(empty) {
		t.Fatal("an empty input is no video")
	}
	for _, err := range []error{nil, errors.New("ffmpeg: exit status 1: out of memory"), errors.New("stream: record: HTTP 500")} {
		if noVideo(err) {
			t.Fatalf("%v", err)
		}
	}
}
