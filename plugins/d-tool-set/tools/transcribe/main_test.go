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
			args: []string{media, "--backend", "whisper", "--start", "10", "--end", "20.5", "--lang", "en", "--model", model, "--cache-dir", cacheDir},
		},
		{
			name: "positional_last",
			args: []string{"--backend", "whisper", "--start", "10", "--end", "20.5", "--lang", "en", "--model", model, "--cache-dir", cacheDir, media},
		},
		{
			name: "positional_interleaved_with_equals",
			args: []string{"--backend=whisper", "--start=00:00:10", media, "--end=00:00:20.5", "--lang=en", "--model=" + model, "--cache-dir=" + cacheDir},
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
			if cfg.Model != model {
				t.Errorf("Model = %q, want %q", cfg.Model, model)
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
			if cfg.CLI != "whisper-cli" {
				t.Errorf("CLI = %q, want whisper-cli", cfg.CLI)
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

	t.Chdir(dir)

	cfg, err := parseConfig([]string{"--backend", "whisper", "--model", model, "--", "-weird.wav"}, nil)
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
		"TRANSCRIBE_BACKEND":       "whisper",
		"TRANSCRIBE_WHISPER_MODEL": envModel,
		"TRANSCRIBE_WHISPER_CLI":   "/env/bin/whisper-cli",
	}
	getenv := func(k string) string { return env[k] }

	cfg, err := parseConfig([]string{media}, getenv)
	if err != nil {
		t.Fatalf("env fallback parseConfig error: %v", err)
	}
	if cfg.Model != envModel {
		t.Errorf("Model = %q, want %q", cfg.Model, envModel)
	}
	if cfg.CLI != "/env/bin/whisper-cli" {
		t.Errorf("CLI = %q, want /env/bin/whisper-cli", cfg.CLI)
	}

	cfg2, err := parseConfig([]string{media, "--model", flagModel, "--whisper-cli", "/flag/whisper-cli"}, getenv)
	if err != nil {
		t.Fatalf("flag override parseConfig error: %v", err)
	}
	if cfg2.Model != flagModel {
		t.Errorf("Model = %q, want %q", cfg2.Model, flagModel)
	}
	if cfg2.CLI != "/flag/whisper-cli" {
		t.Errorf("CLI = %q, want /flag/whisper-cli", cfg2.CLI)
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
	ggufDir := filepath.Join(dir, "dir.gguf")
	if err := os.Mkdir(ggufDir, 0o755); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		args []string
	}{
		{"no_args", []string{}},
		{"missing_media", []string{"--model", model}},
		{"extra_positional", []string{media, media, "--model", model}},
		{"missing_model", []string{media, "--backend", "whisper"}},
		{"missing_model_file", []string{media, "--backend", "whisper", "--model", filepath.Join(dir, "nope.bin")}},
		{"model_is_dir", []string{media, "--backend", "whisper", "--model", subdir}},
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
		{"unknown_backend_flag", []string{media, "--backend", "bogus"}},
		{"empty_backend_flag", []string{media, "--backend", ""}},
		{"speech_empty_model", []string{media, "--model", ""}},
		{"speech_whitespace_model", []string{media, "--model", "   "}},
		{"speech_missing_gguf", []string{media, "--model", filepath.Join(dir, "missing.gguf")}},
		{"speech_gguf_is_dir", []string{media, "--model", ggufDir}},
		{"speech_empty_cli", []string{media, "--speech-cli", ""}},
		{"speech_conflicts_whisper_cli", []string{media, "--whisper-cli", "/usr/bin/whisper-cli"}},
		{"whisper_empty_cli", []string{media, "--backend", "whisper", "--model", model, "--whisper-cli", ""}},
		{"whisper_conflicts_speech_cli", []string{media, "--backend", "whisper", "--model", model, "--speech-cli", "/usr/bin/speech"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseConfig(tc.args, nil); err == nil {
				t.Errorf("parseConfig(%v) succeeded, want error", tc.args)
			}
		})
	}
}

func TestRunHelpAndFailureLeaveStdoutEmpty(t *testing.T) {
	for _, helpFlag := range []string{"-h", "--help"} {
		var stdout, stderr bytes.Buffer
		code := run([]string{helpFlag}, nil, &stdout, &stderr)
		if code != 0 {
			t.Errorf("%s exit code = %d, want 0", helpFlag, code)
		}
		if stdout.Len() != 0 {
			t.Errorf("%s wrote to stdout: %q", helpFlag, stdout.String())
		}
		for _, want := range []string{"Usage:", "--backend", "--model", "--speech-cli", "--whisper-cli"} {
			if !strings.Contains(stderr.String(), want) {
				t.Errorf("%s stderr missing %q: %q", helpFlag, want, stderr.String())
			}
		}
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{"--unknown"}, nil, &stdout, &stderr)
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

func TestParseConfigSpeechDefaults(t *testing.T) {
	dir := t.TempDir()
	dashMedia := createDummyFile(t, dir, "-weird.wav")

	t.Chdir(dir)

	cfg, err := parseConfig([]string{"--", "-weird.wav"}, nil)
	if err != nil {
		t.Fatalf("parseConfig error: %v", err)
	}
	if cfg.MediaFile != dashMedia {
		t.Errorf("MediaFile = %q, want %q", cfg.MediaFile, dashMedia)
	}
	if cfg.Backend != BackendSpeech {
		t.Errorf("default Backend = %q, want %q", cfg.Backend, BackendSpeech)
	}
	if cfg.Model != DefaultSpeechModel {
		t.Errorf("default Model = %q, want %q", cfg.Model, DefaultSpeechModel)
	}
	if cfg.CLI != DefaultSpeechCLI {
		t.Errorf("default CLI = %q, want %q", cfg.CLI, DefaultSpeechCLI)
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

func TestParseConfigSpeechModels(t *testing.T) {
	dir := t.TempDir()
	media := createDummyFile(t, dir, "audio.wav")
	ggufLower := createDummyFile(t, dir, "local.gguf")
	ggufUpper := createDummyFile(t, dir, "LOCAL.GGUF")

	t.Run("catalog_names_pass_through", func(t *testing.T) {
		for _, want := range []string{"haas-ja-v1.5:q4_k", "qwen3-asr-0.6b"} {
			cfg, err := parseConfig([]string{media, "--model", "  " + want + "  "}, nil)
			if err != nil {
				t.Fatalf("parseConfig(--model %q) error: %v", want, err)
			}
			if cfg.Backend != BackendSpeech {
				t.Errorf("Backend = %q, want %q", cfg.Backend, BackendSpeech)
			}
			if cfg.Model != want {
				t.Errorf("Model = %q, want %q", cfg.Model, want)
			}
		}
	})

	t.Run("local_gguf_model_resolved_case_insensitive", func(t *testing.T) {
		t.Chdir(dir)
		for _, tc := range []struct {
			arg  string
			want string
		}{
			{"local.gguf", ggufLower},
			{"LOCAL.GGUF", ggufUpper},
		} {
			cfg, err := parseConfig([]string{media, "--model", tc.arg}, nil)
			if err != nil {
				t.Fatalf("parseConfig(--model %q) error: %v", tc.arg, err)
			}
			if cfg.Model != tc.want {
				t.Errorf("Model = %q, want %q", cfg.Model, tc.want)
			}
		}
	})
}

func TestParseConfigSpeechEnvAndPrecedence(t *testing.T) {
	dir := t.TempDir()
	media := createDummyFile(t, dir, "audio.wav")
	gguf := createDummyFile(t, dir, "local.gguf")

	env := map[string]string{
		"TRANSCRIBE_BACKEND":      "speech",
		"TRANSCRIBE_SPEECH_MODEL": "haas-ja-v1.5:q4_k",
		"TRANSCRIBE_SPEECH_CLI":   "  /env/bin/speech  ",
	}
	getenv := func(k string) string { return env[k] }

	cfg, err := parseConfig([]string{media}, getenv)
	if err != nil {
		t.Fatalf("env fallback error: %v", err)
	}
	if cfg.Backend != BackendSpeech || cfg.Model != "haas-ja-v1.5:q4_k" || cfg.CLI != "/env/bin/speech" {
		t.Errorf("env config = (%q, %q, %q)", cfg.Backend, cfg.Model, cfg.CLI)
	}

	cfg2, err := parseConfig([]string{media, "--model", gguf, "--speech-cli", "/flag/speech"}, getenv)
	if err != nil {
		t.Fatalf("flag override error: %v", err)
	}
	if cfg2.Model != gguf || cfg2.CLI != "/flag/speech" {
		t.Errorf("flag override = (%q, %q), want (%q, /flag/speech)", cfg2.Model, cfg2.CLI, gguf)
	}

	blank := func(string) string { return "   " }
	cfg3, err := parseConfig([]string{media}, blank)
	if err != nil {
		t.Fatalf("blank env fallback error: %v", err)
	}
	if cfg3.Backend != BackendSpeech || cfg3.Model != DefaultSpeechModel || cfg3.CLI != DefaultSpeechCLI {
		t.Errorf("blank env = (%q, %q, %q)", cfg3.Backend, cfg3.Model, cfg3.CLI)
	}

	whisperEnv := func(k string) string {
		if k == "TRANSCRIBE_BACKEND" {
			return "whisper"
		}
		return ""
	}
	cfg4, err := parseConfig([]string{media, "--backend", "speech"}, whisperEnv)
	if err != nil {
		t.Fatalf("flag backend override error: %v", err)
	}
	if cfg4.Backend != BackendSpeech || cfg4.Model != DefaultSpeechModel {
		t.Errorf("backend override = (%q, %q)", cfg4.Backend, cfg4.Model)
	}

	badEnv := func(k string) string {
		if k == "TRANSCRIBE_BACKEND" {
			return "bogus"
		}
		return ""
	}
	if _, err := parseConfig([]string{media}, badEnv); err == nil {
		t.Errorf("parseConfig with invalid TRANSCRIBE_BACKEND succeeded, want error")
	}
}
