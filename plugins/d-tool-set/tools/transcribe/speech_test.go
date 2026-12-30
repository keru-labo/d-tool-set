package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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

func TestRunSpeech(t *testing.T) {
	t.Run("verifies_argv_and_ignores_noisy_stderr", func(t *testing.T) {
		dir := t.TempDir()
		argsLog := filepath.Join(dir, "args.txt")
		wavPath := filepath.Join(dir, "audio.wav")
		scriptPath := filepath.Join(dir, "fake-speech")
		script := fmt.Sprintf(`#!/bin/sh
set -eu
printf '%%s\n' "$@" > %q
echo "loading model weights..." >&2
echo "vad progress 50%%" >&2
printf '  {"file":"%s","text":" こんにちは ","stop":"complete","segments":[{"start":0.1,"end":0.95,"text":" こんにちは "}]}  \n'
`, argsLog, wavPath)
		if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}

		got, err := RunSpeech(context.Background(), scriptPath, "haas-ja-v1.5:q4_k", "ja", wavPath)
		if err != nil {
			t.Fatalf("RunSpeech error: %v", err)
		}

		rawArgs, err := os.ReadFile(argsLog)
		if err != nil {
			t.Fatalf("read args log: %v", err)
		}
		gotArgs := strings.Split(strings.TrimSpace(string(rawArgs)), "\n")
		wantArgs := []string{
			"asr",
			"--vad", "silero-vad",
			"--timestamps",
			"--format", "json",
			"--language", "ja",
			"--",
			"haas-ja-v1.5:q4_k",
			wavPath,
		}
		if !slices.Equal(gotArgs, wantArgs) {
			t.Errorf("argv = %q, want %q", gotArgs, wantArgs)
		}

		if got.File != wavPath || got.Text != " こんにちは " || got.Stop != "complete" {
			t.Errorf("unexpected speechOutput: %+v", got)
		}
		if len(got.Segments) != 1 || got.Segments[0] != (speechSegment{Start: 0.1, End: 0.95, Text: " こんにちは "}) {
			t.Errorf("unexpected segments: %+v", got.Segments)
		}
	})

	t.Run("exit_3_model_limit_reports_stderr", func(t *testing.T) {
		dir := t.TempDir()
		scriptPath := filepath.Join(dir, "fake-speech-exit3")
		script := `#!/bin/sh
echo "model_limit: audio exceeds context" >&2
echo '{"file":"a.wav","text":"partial","stop":"model_limit","segments":[]}'
exit 3
`
		if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}

		_, err := RunSpeech(context.Background(), scriptPath, DefaultSpeechModel, "ja", "/tmp/a.wav")
		if err == nil {
			t.Fatal("RunSpeech succeeded on exit 3, want error")
		}
		if !strings.Contains(err.Error(), "model_limit: audio exceeds context") {
			t.Errorf("error = %q, want stderr detail", err.Error())
		}
	})

	t.Run("nonzero_exit_falls_back_to_stdout", func(t *testing.T) {
		dir := t.TempDir()
		scriptPath := filepath.Join(dir, "fake-speech-stdout-err")
		script := `#!/bin/sh
echo "stdout error detail"
exit 1
`
		if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}

		_, err := RunSpeech(context.Background(), scriptPath, DefaultSpeechModel, "ja", "/tmp/a.wav")
		if err == nil {
			t.Fatal("RunSpeech succeeded on exit 1, want error")
		}
		if !strings.Contains(err.Error(), "stdout error detail") {
			t.Errorf("error = %q, want stdout fallback detail", err.Error())
		}
	})

	t.Run("invalid_json_returns_error", func(t *testing.T) {
		dir := t.TempDir()
		scriptPath := filepath.Join(dir, "fake-speech-bad-json")
		script := `#!/bin/sh
echo "{not-valid-json"
`
		if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}

		if _, err := RunSpeech(context.Background(), scriptPath, DefaultSpeechModel, "ja", "/tmp/a.wav"); err == nil {
			t.Fatal("RunSpeech succeeded on invalid JSON, want error")
		}
	})

	t.Run("empty_stdout_returns_error", func(t *testing.T) {
		dir := t.TempDir()
		scriptPath := filepath.Join(dir, "fake-speech-empty")
		script := `#!/bin/sh
echo "only stderr logs" >&2
`
		if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}

		if _, err := RunSpeech(context.Background(), scriptPath, DefaultSpeechModel, "ja", "/tmp/a.wav"); err == nil {
			t.Fatal("RunSpeech succeeded on empty stdout, want error")
		}
	})

	t.Run("missing_binary_returns_error", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "does-not-exist")
		if _, err := RunSpeech(context.Background(), missing, DefaultSpeechModel, "ja", "/tmp/a.wav"); err == nil {
			t.Fatal("RunSpeech succeeded for missing binary, want error")
		}
	})
}
