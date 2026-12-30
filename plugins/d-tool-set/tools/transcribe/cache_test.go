package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func floatPtr(v float64) *float64 { return &v }

func TestComputeCacheKey(t *testing.T) {
	base := CacheKeyInput{
		File:    "/media/clip.mp4",
		Size:    1024,
		ModUnix: 1700000000000000000,
		Start:   10.5,
		End:     floatPtr(25.0),
		Lang:    "ja",
		Backend: BackendSpeech,
		Model:   DefaultSpeechModel,
	}

	k1 := ComputeCacheKey(base)
	k2 := ComputeCacheKey(base)
	if k1 != k2 {
		t.Fatalf("identical inputs produced different keys: %s vs %s", k1, k2)
	}
	if len(k1) != 64 {
		t.Fatalf("key length = %d, want 64 hex chars", len(k1))
	}

	variants := []struct {
		name  string
		input CacheKeyInput
	}{
		{"file", func() CacheKeyInput { c := base; c.File = "/media/other.mp4"; return c }()},
		{"size", func() CacheKeyInput { c := base; c.Size = 2048; return c }()},
		{"mtime", func() CacheKeyInput { c := base; c.ModUnix++; return c }()},
		{"start", func() CacheKeyInput { c := base; c.Start = 11.0; return c }()},
		{"end_value", func() CacheKeyInput { c := base; c.End = floatPtr(26.0); return c }()},
		{"end_nil", func() CacheKeyInput { c := base; c.End = nil; return c }()},
		{"lang", func() CacheKeyInput { c := base; c.Lang = "en"; return c }()},
		{"backend", func() CacheKeyInput { c := base; c.Backend = BackendWhisper; return c }()},
		{"model", func() CacheKeyInput { c := base; c.Model = "haas-ja-v1.5:q4_k"; return c }()},
	}

	for _, tc := range variants {
		got := ComputeCacheKey(tc.input)
		if got == k1 {
			t.Errorf("changing %s did not change cache key (%s)", tc.name, got)
		}
	}

	endZero := base
	endZero.End = floatPtr(0)
	endNil := base
	endNil.End = nil
	if ComputeCacheKey(endZero) == ComputeCacheKey(endNil) {
		t.Errorf("End=0 and End=nil must produce distinct cache keys")
	}
}

func TestComputeCacheKeyDiffersFromLegacy(t *testing.T) {
	type legacyCacheKeyInput struct {
		File    string   `json:"file"`
		Size    int64    `json:"size"`
		ModUnix int64    `json:"mod_unix_ns"`
		Start   float64  `json:"start"`
		End     *float64 `json:"end"`
		Lang    string   `json:"lang"`
		Model   string   `json:"model"`
	}

	legacy := legacyCacheKeyInput{
		File:    "/media/clip.mp4",
		Size:    1024,
		ModUnix: 1700000000000000000,
		Start:   10.5,
		End:     floatPtr(25.0),
		Lang:    "ja",
		Model:   "/models/ggml-base.bin",
	}
	legacyJSON, err := json.Marshal(legacy)
	if err != nil {
		t.Fatalf("marshal legacy key input: %v", err)
	}
	sum := sha256.Sum256(legacyJSON)
	legacyKey := hex.EncodeToString(sum[:])

	for _, backend := range []Backend{"", BackendSpeech, BackendWhisper} {
		got := ComputeCacheKey(CacheKeyInput{
			File:    legacy.File,
			Size:    legacy.Size,
			ModUnix: legacy.ModUnix,
			Start:   legacy.Start,
			End:     legacy.End,
			Lang:    legacy.Lang,
			Backend: backend,
			Model:   legacy.Model,
		})
		if got == legacyKey {
			t.Errorf("ComputeCacheKey(backend=%q) matched legacy key %s", backend, legacyKey)
		}
	}
}

func TestFileCacheSaveLoad(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "cache")
	cache := FileCache{Dir: dir}
	key := "deadbeef"

	if got, ok, err := cache.Load(key); err != nil || ok || got != nil {
		t.Fatalf("initial Load = (%q, %v, %v), want (nil, false, nil)", got, ok, err)
	}

	want := []byte("{\"file\":\"/tmp/a.wav\",\"text\":\"hello\"}\n")
	if err := cache.Save(key, want); err != nil {
		t.Fatalf("Save error: %v", err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir error: %v", err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp.") {
			t.Errorf("leftover temp file in cache dir: %s", e.Name())
		}
	}

	got, ok, err := cache.Load(key)
	if err != nil || !ok {
		t.Fatalf("Load after Save = (_, %v, %v), want hit", ok, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("Load mismatch: got %q, want %q", got, want)
	}

	updated := []byte("{\"file\":\"/tmp/b.wav\",\"text\":\"updated\"}\n")
	if err := cache.Save(key, updated); err != nil {
		t.Fatalf("overwrite Save error: %v", err)
	}
	got, ok, err = cache.Load(key)
	if err != nil || !ok || !bytes.Equal(got, updated) {
		t.Fatalf("Load after overwrite = (%q, %v, %v), want (%q, true, nil)", got, ok, err, updated)
	}

	dirKey := "is-a-dir"
	if err := os.Mkdir(cache.Path(dirKey), 0o755); err != nil {
		t.Fatalf("mkdir at cache path: %v", err)
	}
	if _, ok, err := cache.Load(dirKey); err == nil || ok {
		t.Fatalf("Load on directory = (_, %v, %v), want error", ok, err)
	}
}
