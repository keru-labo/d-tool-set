package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

type speechSegment struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Text  string  `json:"text"`
}

type speechOutput struct {
	File     string          `json:"file"`
	Text     string          `json:"text"`
	Stop     string          `json:"stop"`
	Segments []speechSegment `json:"segments"`
}

func ConvertSpeechOutput(file string, start, end float64, raw speechOutput) Result {
	segments := make([]Segment, 0, len(raw.Segments))
	for _, item := range raw.Segments {
		trimmed := strings.TrimSpace(item.Text)
		if trimmed == "" {
			continue
		}
		segments = append(segments, Segment{
			Start: RoundSeconds(start + item.Start),
			End:   RoundSeconds(start + item.End),
			Text:  trimmed,
		})
	}
	return Result{
		File:     file,
		Start:    RoundSeconds(start),
		End:      RoundSeconds(end),
		Segments: segments,
		Text:     strings.TrimSpace(raw.Text),
	}
}

func RunSpeech(ctx context.Context, speechCLI, model, lang, wavPath string) (speechOutput, error) {
	resolved, err := exec.LookPath(speechCLI)
	if err != nil {
		return speechOutput{}, fmt.Errorf("speech cli not found (%q): %w", speechCLI, err)
	}
	absCLI, err := filepath.Abs(resolved)
	if err != nil {
		absCLI = resolved
	}

	cmd := exec.CommandContext(ctx, absCLI,
		"asr",
		"--vad", "silero-vad",
		"--timestamps",
		"--format", "json",
		"--language", lang,
		"--",
		model,
		wavPath,
	)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg != "" {
			return speechOutput{}, fmt.Errorf("speech failed: %w: %s", err, msg)
		}
		return speechOutput{}, fmt.Errorf("speech failed: %w", err)
	}

	data := bytes.TrimSpace(stdout.Bytes())
	if len(data) == 0 {
		return speechOutput{}, fmt.Errorf("speech produced empty output")
	}

	var parsed speechOutput
	if err := json.Unmarshal(data, &parsed); err != nil {
		return speechOutput{}, fmt.Errorf("parse speech output: %w", err)
	}
	return parsed, nil
}
