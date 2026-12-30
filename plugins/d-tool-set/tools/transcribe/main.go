package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

var errHelp = errors.New("help requested")

const usageText = `Usage:
  transcribe <media-file> [options]

Options:
  --start T             Start timestamp in seconds or HH:MM:SS[.mmm] (default: 0)
  --end T               End timestamp in seconds or HH:MM:SS[.mmm] (default: EOF)
  --lang CODE           Language code (default: ja)
  --backend NAME        ASR backend: speech or whisper (env: TRANSCRIBE_BACKEND, default: speech)
  --model NAME|PATH     Model identifier or file path
                        speech: catalog NAME[:TYPE] or .gguf path (env: TRANSCRIBE_SPEECH_MODEL, default: haas-ja-v1.5)
                        whisper: GGML model path (env: TRANSCRIBE_WHISPER_MODEL, required)
  --speech-cli PATH     speech.cpp binary path or name (env: TRANSCRIBE_SPEECH_CLI, default: speech)
  --whisper-cli PATH    whisper-cli binary path or name (env: TRANSCRIBE_WHISPER_CLI, default: whisper-cli)
  --cache-dir DIR       Cache directory (default: ~/.cache/d-tool-set/transcribe)
  --no-cache            Bypass cache read and write
  -h, --help            Show this help message
`

func main() {
	os.Exit(run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}

func run(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	return runWithDeps(context.Background(), args, getenv, ExecDeps{}, stdout, stderr)
}

func runWithDeps(ctx context.Context, args []string, getenv func(string) string, deps ExecDeps, stdout, stderr io.Writer) int {
	cfg, err := parseConfig(args, getenv)
	if err != nil {
		if errors.Is(err, errHelp) {
			_, _ = io.WriteString(stderr, usageText)
			return 0
		}
		_, _ = fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}

	res, err := Transcribe(ctx, cfg, deps)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}

	encoded, err := json.Marshal(res)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "error: marshal output: %v\n", err)
		return 1
	}
	encoded = append(encoded, '\n')
	if _, err := stdout.Write(encoded); err != nil {
		_, _ = fmt.Fprintf(stderr, "error: write output: %v\n", err)
		return 1
	}
	return 0
}

func parseConfig(args []string, getenv func(string) string) (Config, error) {
	if getenv == nil {
		getenv = func(string) string { return "" }
	}

	var (
		startStr      string
		startSet      bool
		endStr        string
		endSet        bool
		lang          = "ja"
		backendStr    string
		backendSet    bool
		model         string
		modelSet      bool
		speechCLI     string
		speechCLISet  bool
		whisperCLI    string
		whisperCLISet bool
		cacheDir      string
		noCache       bool
		positionals   []string
	)

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positionals = append(positionals, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			positionals = append(positionals, arg)
			continue
		}

		spec := strings.TrimPrefix(arg[1:], "-")

		name, val, hasEq := strings.Cut(spec, "=")
		switch name {
		case "h", "help":
			if hasEq {
				return Config{}, fmt.Errorf("flag --%s does not take a value", name)
			}
			return Config{}, errHelp
		case "no-cache":
			if hasEq {
				b, err := strconv.ParseBool(val)
				if err != nil {
					return Config{}, fmt.Errorf("invalid boolean value for --no-cache: %q", val)
				}
				noCache = b
			} else {
				noCache = true
			}
		case "start", "end", "lang", "backend", "model", "speech-cli", "whisper-cli", "cache-dir":
			if !hasEq {
				if i+1 >= len(args) {
					return Config{}, fmt.Errorf("flag --%s requires a value", name)
				}
				i++
				val = args[i]
			}
			switch name {
			case "start":
				startStr = val
				startSet = true
			case "end":
				endStr = val
				endSet = true
			case "lang":
				lang = val
			case "backend":
				backendStr = val
				backendSet = true
			case "model":
				model = val
				modelSet = true
			case "speech-cli":
				speechCLI = val
				speechCLISet = true
			case "whisper-cli":
				whisperCLI = val
				whisperCLISet = true
			case "cache-dir":
				cacheDir = val
			}
		default:
			return Config{}, fmt.Errorf("unknown flag: %s", arg)
		}
	}

	if len(positionals) == 0 {
		return Config{}, fmt.Errorf("missing required <media-file> argument")
	}
	if len(positionals) > 1 {
		return Config{}, fmt.Errorf("expected exactly 1 <media-file> argument, got %d", len(positionals))
	}

	var start float64
	if startSet {
		var err error
		start, err = ParseTimestamp(startStr)
		if err != nil {
			return Config{}, fmt.Errorf("invalid --start: %w", err)
		}
	}

	var endPtr *float64
	if endSet {
		endVal, err := ParseTimestamp(endStr)
		if err != nil {
			return Config{}, fmt.Errorf("invalid --end: %w", err)
		}
		if endVal <= start {
			return Config{}, fmt.Errorf("--end (%v) must be greater than --start (%v)", endVal, start)
		}
		endPtr = &endVal
	}

	if strings.TrimSpace(lang) == "" {
		return Config{}, fmt.Errorf("--lang must not be empty")
	}

	backend, err := parseBackend(backendStr, backendSet, getenv, DefaultBackend)
	if err != nil {
		return Config{}, err
	}

	var resolvedModel, resolvedCLI string
	if backend == BackendSpeech {
		if whisperCLISet {
			return Config{}, fmt.Errorf("--whisper-cli cannot be used with --backend speech (use --backend whisper)")
		}
		resolvedModel, resolvedCLI, err = resolveSpeechConfig(model, modelSet, speechCLI, speechCLISet, getenv)
	} else {
		if speechCLISet {
			return Config{}, fmt.Errorf("--speech-cli cannot be used with --backend whisper (use --backend speech)")
		}
		resolvedModel, resolvedCLI, err = resolveWhisperConfig(model, modelSet, whisperCLI, whisperCLISet, getenv)
	}
	if err != nil {
		return Config{}, err
	}

	absMedia, err := filepath.Abs(positionals[0])
	if err != nil {
		return Config{}, fmt.Errorf("resolve media path: %w", err)
	}
	if err := requireRegularFile(absMedia, "media"); err != nil {
		return Config{}, err
	}

	if cacheDir == "" {
		if !noCache {
			home, err := os.UserHomeDir()
			if err != nil {
				return Config{}, fmt.Errorf("determine home directory for cache: %w", err)
			}
			cacheDir = filepath.Join(home, ".cache", "d-tool-set", "transcribe")
		}
	} else {
		cacheDir, err = resolvePath(cacheDir, "--cache-dir")
		if err != nil {
			return Config{}, err
		}
	}

	return Config{
		MediaFile: absMedia,
		Range: TimeRange{
			Start: start,
			End:   endPtr,
		},
		Lang:     lang,
		Backend:  backend,
		Model:    resolvedModel,
		CLI:      resolvedCLI,
		CacheDir: cacheDir,
		NoCache:  noCache,
	}, nil
}

func parseBackend(flagVal string, flagSet bool, getenv func(string) string, defaultBackend Backend) (Backend, error) {
	raw := flagVal
	if !flagSet {
		raw = strings.TrimSpace(getenv("TRANSCRIBE_BACKEND"))
		if raw == "" {
			return defaultBackend, nil
		}
	} else {
		raw = strings.TrimSpace(raw)
	}
	b := Backend(raw)
	if b != BackendSpeech && b != BackendWhisper {
		return "", fmt.Errorf("invalid backend %q (must be %q or %q)", raw, BackendSpeech, BackendWhisper)
	}
	return b, nil
}

func resolveSpeechConfig(model string, modelSet bool, speechCLI string, speechCLISet bool, getenv func(string) string) (string, string, error) {
	if !modelSet {
		model = strings.TrimSpace(getenv("TRANSCRIBE_SPEECH_MODEL"))
		if model == "" {
			model = DefaultSpeechModel
		}
	} else {
		model = strings.TrimSpace(model)
		if model == "" {
			return "", "", fmt.Errorf("--model must not be empty")
		}
	}
	resolvedModel := model
	if strings.HasSuffix(strings.ToLower(model), ".gguf") {
		var err error
		resolvedModel, err = resolvePath(model, "--model")
		if err != nil {
			return "", "", err
		}
		if err := requireRegularFile(resolvedModel, "model"); err != nil {
			return "", "", err
		}
	}
	if !speechCLISet {
		speechCLI = strings.TrimSpace(getenv("TRANSCRIBE_SPEECH_CLI"))
		if speechCLI == "" {
			speechCLI = DefaultSpeechCLI
		}
	} else {
		speechCLI = strings.TrimSpace(speechCLI)
		if speechCLI == "" {
			return "", "", fmt.Errorf("--speech-cli must not be empty")
		}
	}
	resolvedCLI, err := expandHome(speechCLI)
	if err != nil {
		return "", "", fmt.Errorf("expand --speech-cli path: %w", err)
	}
	return resolvedModel, resolvedCLI, nil
}

func resolveWhisperConfig(model string, modelSet bool, whisperCLI string, whisperCLISet bool, getenv func(string) string) (string, string, error) {
	if !modelSet {
		model = getenv("TRANSCRIBE_WHISPER_MODEL")
	}
	if strings.TrimSpace(model) == "" {
		return "", "", fmt.Errorf("whisper model path is required (--model or TRANSCRIBE_WHISPER_MODEL)")
	}
	absModel, err := resolvePath(model, "--model")
	if err != nil {
		return "", "", err
	}
	if err := requireRegularFile(absModel, "model"); err != nil {
		return "", "", err
	}

	if !whisperCLISet {
		whisperCLI = getenv("TRANSCRIBE_WHISPER_CLI")
		if strings.TrimSpace(whisperCLI) == "" {
			whisperCLI = DefaultWhisperCLI
		}
	} else if strings.TrimSpace(whisperCLI) == "" {
		return "", "", fmt.Errorf("--whisper-cli must not be empty")
	}
	whisperCLI, err = expandHome(whisperCLI)
	if err != nil {
		return "", "", fmt.Errorf("expand --whisper-cli path: %w", err)
	}
	return absModel, whisperCLI, nil
}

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
