package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

type TimeRange struct {
	Start float64
	End   *float64
}

type Config struct {
	MediaFile string
	Range     TimeRange
	Lang      string
	Backend   Backend
	Model     string
	CLI       string
	CacheDir  string
	NoCache   bool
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

func ReadWAVDuration(path string) (float64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, fmt.Errorf("open wav: %w", err)
	}
	defer f.Close()

	var riffHeader [12]byte
	if _, err := io.ReadFull(f, riffHeader[:]); err != nil {
		return 0, fmt.Errorf("read wav header: %w", err)
	}
	if string(riffHeader[0:4]) != "RIFF" || string(riffHeader[8:12]) != "WAVE" {
		return 0, fmt.Errorf("invalid wav header in %s", path)
	}

	var (
		hasFmt   bool
		hasData  bool
		byteRate uint32
		dataSize uint32
		chunkHdr [8]byte
	)

	for !(hasFmt && hasData) {
		_, err := io.ReadFull(f, chunkHdr[:])
		if err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				break
			}
			return 0, fmt.Errorf("read wav chunk header: %w", err)
		}
		chunkSize := binary.LittleEndian.Uint32(chunkHdr[4:8])
		paddedSize := int64(chunkSize) + int64(chunkSize&1)

		switch string(chunkHdr[0:4]) {
		case "fmt ":
			if chunkSize < 16 {
				return 0, fmt.Errorf("invalid wav fmt chunk size: %d", chunkSize)
			}
			var fmtBody [16]byte
			if _, err := io.ReadFull(f, fmtBody[:]); err != nil {
				return 0, fmt.Errorf("read wav fmt chunk: %w", err)
			}
			byteRate = binary.LittleEndian.Uint32(fmtBody[8:12])
			hasFmt = true
			if rem := paddedSize - 16; !hasData && rem > 0 {
				if _, err := f.Seek(rem, io.SeekCurrent); err != nil {
					return 0, fmt.Errorf("seek past wav fmt chunk: %w", err)
				}
			}
		case "data":
			dataSize = chunkSize
			hasData = true
			if !hasFmt {
				if _, err := f.Seek(paddedSize, io.SeekCurrent); err != nil {
					return 0, fmt.Errorf("seek past wav data chunk: %w", err)
				}
			}
		default:
			if _, err := f.Seek(paddedSize, io.SeekCurrent); err != nil {
				return 0, fmt.Errorf("seek past wav %q chunk: %w", chunkHdr[0:4], err)
			}
		}
	}

	if !hasFmt || byteRate == 0 {
		return 0, fmt.Errorf("wav missing valid fmt chunk")
	}
	if !hasData {
		return 0, fmt.Errorf("wav missing data chunk")
	}
	if dataSize == 0 {
		return 0, fmt.Errorf("extracted audio is empty (start time may be past end of media)")
	}
	return float64(dataSize) / float64(byteRate), nil
}

func ExtractWAV(ctx context.Context, ffmpegBin, mediaFile, outWAV string, r TimeRange) error {
	if ffmpegBin == "" {
		ffmpegBin = "ffmpeg"
	}
	args := make([]string, 0, 20)
	args = append(args, "-hide_banner", "-loglevel", "error", "-y")
	if r.Start > 0 {
		args = append(args, "-ss", strconv.FormatFloat(r.Start, 'f', -1, 64))
	}
	args = append(args, "-i", mediaFile)
	if r.End != nil {
		args = append(args, "-t", strconv.FormatFloat(*r.End-r.Start, 'f', -1, 64))
	}
	args = append(args, "-vn", "-sn", "-dn", "-ar", "16000", "-ac", "1", "-c:a", "pcm_s16le", outWAV)

	cmd := exec.CommandContext(ctx, ffmpegBin, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("ffmpeg failed: %w: %s", err, msg)
		}
		return fmt.Errorf("ffmpeg failed: %w", err)
	}
	return nil
}

func RunWhisper(ctx context.Context, whisperCLI, modelPath, lang, wavPath, outPrefix string) (whisperOutput, error) {
	resolved, err := exec.LookPath(whisperCLI)
	if err != nil {
		return whisperOutput{}, fmt.Errorf("whisper-cli not found (%q): %w", whisperCLI, err)
	}
	absCLI, err := filepath.Abs(resolved)
	if err != nil {
		absCLI = resolved
	}

	cmd := exec.CommandContext(ctx, absCLI,
		"-m", modelPath,
		"-l", lang,
		"-f", wavPath,
		"-oj",
		"-of", outPrefix,
		"-np",
	)
	if runtime.GOOS == "linux" {
		dirs := []string{filepath.Dir(absCLI)}
		if realPath, err := filepath.EvalSymlinks(absCLI); err == nil {
			realDir := filepath.Dir(realPath)
			if realDir != dirs[0] {
				dirs = append(dirs, realDir)
			}
		}
		cmd.Env = withLibraryPath(os.Environ(), dirs...)
	}

	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return whisperOutput{}, fmt.Errorf("whisper-cli failed: %w: %s", err, msg)
		}
		return whisperOutput{}, fmt.Errorf("whisper-cli failed: %w", err)
	}

	jsonPath := outPrefix + ".json"
	data, err := os.ReadFile(jsonPath)
	if err != nil {
		return whisperOutput{}, fmt.Errorf("read whisper output %s: %w", jsonPath, err)
	}
	var parsed whisperOutput
	if err := json.Unmarshal(data, &parsed); err != nil {
		return whisperOutput{}, fmt.Errorf("parse whisper output %s: %w", jsonPath, err)
	}
	return parsed, nil
}

func Transcribe(ctx context.Context, cfg Config, deps ExecDeps) (Result, error) {
	switch cfg.Backend {
	case BackendSpeech, BackendWhisper:
	default:
		return Result{}, fmt.Errorf("unsupported backend %q (expected %q or %q)", cfg.Backend, BackendSpeech, BackendWhisper)
	}

	info, err := os.Stat(cfg.MediaFile)
	if err != nil {
		return Result{}, fmt.Errorf("stat media file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return Result{}, fmt.Errorf("media path is not a regular file: %s", cfg.MediaFile)
	}

	var (
		cache FileCache
		key   string
	)
	if !cfg.NoCache {
		key = ComputeCacheKey(CacheKeyInput{
			File:    cfg.MediaFile,
			Size:    info.Size(),
			ModUnix: info.ModTime().UnixNano(),
			Start:   cfg.Range.Start,
			End:     cfg.Range.End,
			Lang:    cfg.Lang,
			Backend: cfg.Backend,
			Model:   cfg.Model,
		})
		cache = FileCache{Dir: cfg.CacheDir}
		data, ok, err := cache.Load(key)
		if err != nil {
			return Result{}, fmt.Errorf("load cache: %w", err)
		}
		if ok {
			var res Result
			if err := json.Unmarshal(data, &res); err == nil && res.File != "" {
				if res.Segments == nil {
					res.Segments = []Segment{}
				}
				return res, nil
			}
		}
	}

	tmpDir, err := os.MkdirTemp("", "transcribe-*")
	if err != nil {
		return Result{}, fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	wavPath := filepath.Join(tmpDir, "audio.wav")
	if err := ExtractWAV(ctx, deps.FFmpegBin, cfg.MediaFile, wavPath, cfg.Range); err != nil {
		return Result{}, err
	}

	wavDuration, err := ReadWAVDuration(wavPath)
	if err != nil {
		return Result{}, err
	}

	end := cfg.Range.Start + wavDuration
	if cfg.Range.End != nil {
		end = *cfg.Range.End
	}

	var res Result
	switch cfg.Backend {
	case BackendSpeech:
		raw, err := RunSpeech(ctx, cfg.CLI, cfg.Model, cfg.Lang, wavPath)
		if err != nil {
			return Result{}, err
		}
		res = ConvertSpeechOutput(cfg.MediaFile, cfg.Range.Start, end, raw)
	case BackendWhisper:
		outPrefix := filepath.Join(tmpDir, "whisper")
		raw, err := RunWhisper(ctx, cfg.CLI, cfg.Model, cfg.Lang, wavPath, outPrefix)
		if err != nil {
			return Result{}, err
		}
		res = ConvertWhisperOutput(cfg.MediaFile, cfg.Range.Start, end, raw)
	}

	if !cfg.NoCache {
		data, err := json.Marshal(res)
		if err != nil {
			return Result{}, fmt.Errorf("marshal cache: %w", err)
		}
		if err := cache.Save(key, append(data, '\n')); err != nil {
			return Result{}, fmt.Errorf("save cache: %w", err)
		}
	}
	return res, nil
}

func withLibraryPath(env []string, dirs ...string) []string {
	var updated []string
	idx := -1
	for i, kv := range env {
		if val, ok := strings.CutPrefix(kv, "LD_LIBRARY_PATH="); ok {
			idx = i
			if val != "" {
				updated = filepath.SplitList(val)
			}
			break
		}
	}
	for _, d := range dirs {
		if d != "" && !slices.Contains(updated, d) {
			updated = append(updated, d)
		}
	}
	entry := "LD_LIBRARY_PATH=" + strings.Join(updated, string(filepath.ListSeparator))
	if idx >= 0 {
		out := slices.Clone(env)
		out[idx] = entry
		return out
	}
	out := make([]string, len(env)+1)
	copy(out, env)
	out[len(env)] = entry
	return out
}
