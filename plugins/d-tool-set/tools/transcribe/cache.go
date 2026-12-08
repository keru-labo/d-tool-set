package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type CacheKeyInput struct {
	File    string   `json:"file"`
	Size    int64    `json:"size"`
	ModUnix int64    `json:"mod_unix_ns"`
	Start   float64  `json:"start"`
	End     *float64 `json:"end"`
	Lang    string   `json:"lang"`
	Model   string   `json:"model"`
}

func ComputeCacheKey(in CacheKeyInput) string {
	normalized := in
	if normalized.Start == 0 {
		normalized.Start = 0
	}
	if in.End != nil {
		e := *in.End
		if e == 0 {
			e = 0
		}
		normalized.End = &e
	}
	data, err := json.Marshal(normalized)
	if err != nil {
		panic(fmt.Sprintf("marshal cache key input: %v", err))
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

type FileCache struct {
	Dir string
}

func (c FileCache) Path(key string) string {
	return filepath.Join(c.Dir, key+".json")
}

func (c FileCache) Load(key string) (Result, bool, error) {
	data, err := os.ReadFile(c.Path(key))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Result{}, false, nil
		}
		return Result{}, false, err
	}
	var res Result
	if err := json.Unmarshal(data, &res); err != nil || res.File == "" {
		return Result{}, false, nil
	}
	if res.Segments == nil {
		res.Segments = []Segment{}
	}
	return res, true, nil
}

func (c FileCache) Save(key string, res Result) error {
	if err := os.MkdirAll(c.Dir, 0o755); err != nil {
		return err
	}
	if res.Segments == nil {
		res.Segments = []Segment{}
	}
	data, err := json.Marshal(res)
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(c.Dir, key+".tmp.*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	renamed := false
	defer func() {
		if !renamed {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, c.Path(key)); err != nil {
		return err
	}
	renamed = true
	return nil
}
