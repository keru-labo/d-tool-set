package main

import (
	"os"
	"path/filepath"
	"testing"
)

func createDummyFile(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("dummy"), 0o644); err != nil {
		t.Fatalf("create dummy file %s: %v", p, err)
	}
	return p
}

func TestParseConfigPositionsAndFlags(t *testing.T) {
	dir := t.TempDir()
	media := createDummyFile(t, dir, "audio.wav")
	model := createDummyFile(t, dir, "model.bin")
	cacheDir := filepath.Join(dir, "cache")

	cases := []struct {
		name string
		args []string
	}{
		{
			name: "positional_first",
			args: []string{media, "--start", "10", "--end", "20.5", "--lang", "en", "--model", model, "--cache-dir", cacheDir},
		},
		{
			name: "positional_last",
			args: []string{"--start", "10", "--end", "20.5", "--lang", "en", "--model", model, "--cache-dir", cacheDir, media},
		},
		{
			name: "positional_interleaved_with_equals",
			args: []string{"--start=00:00:10", media, "--end=00:00:20.5", "--lang=en", "--model=" + model, "--cache-dir=" + cacheDir},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := parseConfig(tc.args, nil)
			if err != nil {
				t.Fatalf("parseConfig error: %v", err)
			}
			if cfg.MediaFile != media {
				t.Errorf("MediaFile = %q, want %q", cfg.MediaFile, media)
			}
			if cfg.ModelPath != model {
				t.Errorf("ModelPath = %q, want %q", cfg.ModelPath, model)
			}
			if cfg.Range.Start != 10 {
				t.Errorf("Start = %v, want 10", cfg.Range.Start)
			}
			if cfg.Range.End == nil || *cfg.Range.End != 20.5 {
				t.Errorf("End = %v, want 20.5", cfg.Range.End)
			}
			if cfg.Lang != "en" {
				t.Errorf("Lang = %q, want en", cfg.Lang)
			}
			if cfg.WhisperCLI != "whisper-cli" {
				t.Errorf("WhisperCLI = %q, want whisper-cli", cfg.WhisperCLI)
			}
			if cfg.CacheDir != cacheDir {
				t.Errorf("CacheDir = %q, want %q", cfg.CacheDir, cacheDir)
			}
		})
	}
}
