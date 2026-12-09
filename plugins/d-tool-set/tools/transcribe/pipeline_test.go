package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestConvertWhisperOutput(t *testing.T) {
	raw := whisperOutput{
		Transcription: []whisperItem{
			{Offsets: whisperOffsets{From: 0, To: 380}, Text: " 言いた"},
			{Offsets: whisperOffsets{From: 380, To: 900}, Text: "   "},
			{Offsets: whisperOffsets{From: 900, To: 1525}, Text: "かった"},
		},
	}

	res := ConvertWhisperOutput("/media/clip.mp4", 10.1, 15.0, raw)
	if res.File != "/media/clip.mp4" {
		t.Errorf("File = %q", res.File)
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
		t.Errorf("Segments[0] = %+v", res.Segments[0])
	}
	if res.Segments[1] != (Segment{Start: 11.0, End: 11.625, Text: "かった"}) {
		t.Errorf("Segments[1] = %+v", res.Segments[1])
	}

	enRaw := whisperOutput{
		Transcription: []whisperItem{
			{Offsets: whisperOffsets{From: 0, To: 500}, Text: " Hello"},
			{Offsets: whisperOffsets{From: 500, To: 1000}, Text: " world."},
		},
	}
	enRes := ConvertWhisperOutput("/media/en.wav", 0, 1, enRaw)
	if enRes.Text != "Hello world." {
		t.Errorf("English Text = %q, want %q", enRes.Text, "Hello world.")
	}

	emptyRes := ConvertWhisperOutput("/media/empty.wav", 0, 2.0, whisperOutput{})
	data, err := json.Marshal(emptyRes)
	if err != nil {
		t.Fatalf("marshal empty result: %v", err)
	}
	if !strings.Contains(string(data), `"segments":[]`) {
		t.Errorf("empty segments JSON = %s, want \"segments\":[]", string(data))
	}
}
