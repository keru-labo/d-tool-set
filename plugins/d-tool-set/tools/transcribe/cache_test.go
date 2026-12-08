package main

import (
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
		Model:   "/models/ggml-base.bin",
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
		{"model", func() CacheKeyInput { c := base; c.Model = "/models/ggml-large.bin"; return c }()},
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

func TestFileCacheSaveLoad(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "cache")
	cache := FileCache{Dir: dir}
	key := "deadbeef"

	if _, ok, err := cache.Load(key); err != nil || ok {
		t.Fatalf("initial Load = (_, %v, %v), want miss with nil error", ok, err)
	}

	want := Result{
		File:     "/tmp/a.wav",
		Start:    1.5,
		End:      3.25,
		Segments: []Segment{{Start: 1.5, End: 2.0, Text: "hello"}},
		Text:     "hello",
	}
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
	if got.File != want.File || got.Start != want.Start || got.End != want.End || got.Text != want.Text || len(got.Segments) != 1 || got.Segments[0] != want.Segments[0] {
		t.Fatalf("Load mismatch: got %+v, want %+v", got, want)
	}

	if err := os.WriteFile(cache.Path(key), []byte("{corrupt"), 0o644); err != nil {
		t.Fatalf("write corrupt file: %v", err)
	}
	if _, ok, err := cache.Load(key); err != nil || ok {
		t.Fatalf("corrupt cache Load = (_, %v, %v), want miss with nil error", ok, err)
	}

	if err := os.WriteFile(cache.Path(key), []byte("{}"), 0o644); err != nil {
		t.Fatalf("write empty json file: %v", err)
	}
	if _, ok, err := cache.Load(key); err != nil || ok {
		t.Fatalf("empty object cache Load = (_, %v, %v), want miss with nil error", ok, err)
	}
}
