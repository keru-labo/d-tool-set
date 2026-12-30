package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestConvertSpeechOutput(t *testing.T) {
	raw := speechOutput{
		File: "/tmp/audio.wav",
		Text: "  言いたかった  ",
		Stop: "complete",
		Segments: []speechSegment{
			{Start: 0.0, End: 0.3804, Text: " 言いた "},
			{Start: 0.3804, End: 0.9, Text: "  \t\n "},
			{Start: 0.9, End: 1.5256, Text: "かった"},
		},
	}

	res := ConvertSpeechOutput("/media/clip.mp4", 10.1, 15.0, raw)
	if res.File != "/media/clip.mp4" {
		t.Errorf("File = %q, want /media/clip.mp4", res.File)
	}
	if res.Start != 10.1 || res.End != 15.0 {
		t.Errorf("Start/End = %v/%v, want 10.1/15.0", res.Start, res.End)
	}
	if res.Text != "言いたかった" {
		t.Errorf("Text = %q, want %q", res.Text, "言いたかった")
	}
	if len(res.Segments) != 2 {
		t.Fatalf("len(Segments) = %d, want 2", len(res.Segments))
	}
	if res.Segments[0] != (Segment{Start: 10.1, End: 10.48, Text: "言いた"}) {
		t.Errorf("Segments[0] = %+v, want {10.1 10.48 言いた}", res.Segments[0])
	}
	if res.Segments[1] != (Segment{Start: 11.0, End: 11.626, Text: "かった"}) {
		t.Errorf("Segments[1] = %+v, want {11.0 11.626 かった}", res.Segments[1])
	}

	emptyRes := ConvertSpeechOutput("/media/empty.wav", 0, 2.0, speechOutput{
		Text: "  untimed text  ",
		Segments: []speechSegment{
			{Start: 0.1, End: 0.2, Text: "   "},
		},
	})
	if emptyRes.Text != "untimed text" {
		t.Errorf("untimed Text = %q, want %q", emptyRes.Text, "untimed text")
	}
	data, err := json.Marshal(emptyRes)
	if err != nil {
		t.Fatalf("marshal empty result: %v", err)
	}
	if !strings.Contains(string(data), `"segments":[]`) {
		t.Errorf("empty segments JSON = %s, want \"segments\":[]", string(data))
	}
}
