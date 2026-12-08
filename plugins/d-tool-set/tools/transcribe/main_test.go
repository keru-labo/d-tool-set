package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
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
			cfg, err := parseConfig(tc.args, func(string) string { return "" })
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

func TestParseConfigDoubleDashAndDefaults(t *testing.T) {
	dir := t.TempDir()
	dashMedia := createDummyFile(t, dir, "-weird.wav")
	model := createDummyFile(t, dir, "model.bin")

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	cfg, err := parseConfig([]string{"--model", model, "--", "-weird.wav"}, func(string) string { return "" })
	if err != nil {
		t.Fatalf("parseConfig error: %v", err)
	}
	if cfg.MediaFile != dashMedia {
		t.Errorf("MediaFile = %q, want %q", cfg.MediaFile, dashMedia)
	}
	if cfg.Lang != "ja" {
		t.Errorf("default Lang = %q, want ja", cfg.Lang)
	}
	if cfg.Range.Start != 0 || cfg.Range.End != nil {
		t.Errorf("default Range = %+v, want {0, nil}", cfg.Range)
	}
	if cfg.NoCache {
		t.Errorf("default NoCache = true, want false")
	}
	if !strings.HasSuffix(cfg.CacheDir, filepath.Join(".cache", "d-tool-set", "transcribe")) {
		t.Errorf("default CacheDir = %q, want suffix .cache/d-tool-set/transcribe", cfg.CacheDir)
	}
}

func TestParseConfigEnvFallbackAndPrecedence(t *testing.T) {
	dir := t.TempDir()
	media := createDummyFile(t, dir, "audio.wav")
	envModel := createDummyFile(t, dir, "env-model.bin")
	flagModel := createDummyFile(t, dir, "flag-model.bin")

	env := map[string]string{
		"TRANSCRIBE_WHISPER_MODEL": envModel,
		"TRANSCRIBE_WHISPER_CLI":   "/env/bin/whisper-cli",
	}
	getenv := func(k string) string { return env[k] }

	cfg, err := parseConfig([]string{media}, getenv)
	if err != nil {
		t.Fatalf("env fallback parseConfig error: %v", err)
	}
	if cfg.ModelPath != envModel {
		t.Errorf("ModelPath = %q, want %q", cfg.ModelPath, envModel)
	}
	if cfg.WhisperCLI != "/env/bin/whisper-cli" {
		t.Errorf("WhisperCLI = %q, want /env/bin/whisper-cli", cfg.WhisperCLI)
	}

	cfg2, err := parseConfig([]string{media, "--model", flagModel, "--whisper-cli", "/flag/whisper-cli"}, getenv)
	if err != nil {
		t.Fatalf("flag override parseConfig error: %v", err)
	}
	if cfg2.ModelPath != flagModel {
		t.Errorf("ModelPath = %q, want %q", cfg2.ModelPath, flagModel)
	}
	if cfg2.WhisperCLI != "/flag/whisper-cli" {
		t.Errorf("WhisperCLI = %q, want /flag/whisper-cli", cfg2.WhisperCLI)
	}
}

func TestParseConfigErrors(t *testing.T) {
	dir := t.TempDir()
	media := createDummyFile(t, dir, "audio.wav")
	model := createDummyFile(t, dir, "model.bin")
	subdir := filepath.Join(dir, "subdir")
	if err := os.Mkdir(subdir, 0o755); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		args []string
	}{
		{"no_args", []string{}},
		{"missing_media", []string{"--model", model}},
		{"extra_positional", []string{media, media, "--model", model}},
		{"missing_model", []string{media}},
		{"missing_model_file", []string{media, "--model", filepath.Join(dir, "nope.bin")}},
		{"model_is_dir", []string{media, "--model", subdir}},
		{"missing_media_file", []string{filepath.Join(dir, "nope.wav"), "--model", model}},
		{"media_is_dir", []string{subdir, "--model", model}},
		{"end_equals_start", []string{media, "--model", model, "--start", "10", "--end", "10"}},
		{"end_less_than_start", []string{media, "--model", model, "--start", "10", "--end", "5"}},
		{"end_zero_default_start", []string{media, "--model", model, "--end", "0"}},
		{"invalid_start", []string{media, "--model", model, "--start", "-1"}},
		{"invalid_end", []string{media, "--model", model, "--end", "00:60:00"}},
		{"unknown_flag", []string{media, "--model", model, "--bogus"}},
		{"missing_flag_value", []string{media, "--model"}},
		{"empty_lang", []string{media, "--model", model, "--lang", ""}},
		{"invalid_no_cache_bool", []string{media, "--model", model, "--no-cache=maybe"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseConfig(tc.args, func(string) string { return "" }); err == nil {
				t.Errorf("parseConfig(%v) succeeded, want error", tc.args)
			}
		})
	}
}

func TestRunHelpAndFailureLeaveStdoutEmpty(t *testing.T) {
	for _, helpFlag := range []string{"-h", "--help"} {
		var stdout, stderr bytes.Buffer
		code := run([]string{helpFlag}, func(string) string { return "" }, &stdout, &stderr)
		if code != 0 {
			t.Errorf("%s exit code = %d, want 0", helpFlag, code)
		}
		if stdout.Len() != 0 {
			t.Errorf("%s wrote to stdout: %q", helpFlag, stdout.String())
		}
		if !strings.Contains(stderr.String(), "Usage:") {
			t.Errorf("%s stderr missing usage: %q", helpFlag, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{"--unknown"}, func(string) string { return "" }, &stdout, &stderr)
	if code == 0 {
		t.Errorf("invalid flag exit code = 0, want non-zero")
	}
	if stdout.Len() != 0 {
		t.Errorf("failure wrote to stdout: %q", stdout.String())
	}
	if stderr.Len() == 0 {
		t.Errorf("failure wrote nothing to stderr")
	}
}
