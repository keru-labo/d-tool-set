package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var errHelp = errors.New("help requested")

const usageText = `Usage:
  transcribe <media-file> [options]

Options:
  --start T             Start timestamp in seconds or HH:MM:SS[.mmm] (default: 0)
  --end T               End timestamp in seconds or HH:MM:SS[.mmm] (default: EOF)
  --lang CODE           Language code (default: ja)
  --model PATH          Whisper GGML model path (env: TRANSCRIBE_WHISPER_MODEL)
  --whisper-cli PATH    whisper-cli binary path or name (env: TRANSCRIBE_WHISPER_CLI, default: whisper-cli)
  --cache-dir DIR       Cache directory (default: ~/.cache/d-tool-set/transcribe)
  --no-cache            Bypass cache read and write
  -h, --help            Show this help message
`

func requireRegularFile(path, label string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("%s file %q: %w", label, path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s path %q is not a regular file", label, path)
	}
	return nil
}

func resolvePath(path, flagName string) (string, error) {
	expanded, err := expandHome(path)
	if err != nil {
		return "", fmt.Errorf("expand %s path: %w", flagName, err)
	}
	abs, err := filepath.Abs(expanded)
	if err != nil {
		return "", fmt.Errorf("resolve %s path: %w", flagName, err)
	}
	return abs, nil
}

func expandHome(path string) (string, error) {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if path == "~" {
		return home, nil
	}
	return filepath.Join(home, path[2:]), nil
}
