package main

import "strings"

type TimeRange struct {
	Start float64
	End   *float64
}

type Config struct {
	MediaFile  string
	Range      TimeRange
	Lang       string
	ModelPath  string
	WhisperCLI string
	CacheDir   string
	NoCache    bool
}

type Segment struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Text  string  `json:"text"`
}

type Result struct {
	File     string    `json:"file"`
	Start    float64   `json:"start"`
	End      float64   `json:"end"`
	Segments []Segment `json:"segments"`
	Text     string    `json:"text"`
}

type whisperOffsets struct {
	From int64 `json:"from"`
	To   int64 `json:"to"`
}

type whisperItem struct {
	Offsets whisperOffsets `json:"offsets"`
	Text    string         `json:"text"`
}

type whisperOutput struct {
	Transcription []whisperItem `json:"transcription"`
}

type ExecDeps struct {
	FFmpegBin string
}

func ConvertWhisperOutput(file string, start, end float64, raw whisperOutput) Result {
	segments := make([]Segment, 0, len(raw.Transcription))
	var fullText strings.Builder
	for _, item := range raw.Transcription {
		trimmed := strings.TrimSpace(item.Text)
		if trimmed == "" {
			continue
		}
		fullText.WriteString(item.Text)
		segments = append(segments, Segment{
			Start: RoundSeconds(start + float64(item.Offsets.From)/1000.0),
			End:   RoundSeconds(start + float64(item.Offsets.To)/1000.0),
			Text:  trimmed,
		})
	}
	return Result{
		File:     file,
		Start:    RoundSeconds(start),
		End:      RoundSeconds(end),
		Segments: segments,
		Text:     strings.TrimSpace(fullText.String()),
	}
}
