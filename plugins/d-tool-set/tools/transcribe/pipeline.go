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
	"strconv"
	"strings"
)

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
	FFmpegBin  string
	WhisperCLI string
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

	for {
		_, err := io.ReadFull(f, chunkHdr[:])
		if err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				break
			}
			return 0, fmt.Errorf("read wav chunk header: %w", err)
		}
		chunkID := string(chunkHdr[0:4])
		chunkSize := binary.LittleEndian.Uint32(chunkHdr[4:8])
		paddedSize := int64(chunkSize) + int64(chunkSize&1)

		switch chunkID {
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
			if rem := paddedSize - 16; rem > 0 {
				if _, err := f.Seek(rem, io.SeekCurrent); err != nil {
					return 0, fmt.Errorf("seek past wav fmt chunk: %w", err)
				}
			}
		case "data":
			dataSize = chunkSize
			hasData = true
			if hasFmt {
				goto done
			}
			if _, err := f.Seek(paddedSize, io.SeekCurrent); err != nil {
				return 0, fmt.Errorf("seek past wav data chunk: %w", err)
			}
		default:
			if _, err := f.Seek(paddedSize, io.SeekCurrent); err != nil {
				return 0, fmt.Errorf("seek past wav %q chunk: %w", chunkID, err)
			}
		}
	}

done:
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
	args := []string{"-hide_banner", "-loglevel", "error", "-y"}
	if r.Start > 0 {
		args = append(args, "-ss", formatSecondsArg(r.Start))
	}
	args = append(args, "-i", mediaFile)
	if r.End != nil {
		args = append(args, "-t", formatSecondsArg(*r.End-r.Start))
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
	info, err := os.Stat(cfg.MediaFile)
	if err != nil {
		return Result{}, fmt.Errorf("stat media file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return Result{}, fmt.Errorf("media path is not a regular file: %s", cfg.MediaFile)
	}

	key := ComputeCacheKey(CacheKeyInput{
		File:    cfg.MediaFile,
		Size:    info.Size(),
		ModUnix: info.ModTime().UTC().UnixNano(),
		Start:   cfg.Range.Start,
		End:     cfg.Range.End,
		Lang:    cfg.Lang,
		Model:   cfg.ModelPath,
	})

	cache := FileCache{Dir: cfg.CacheDir}
	if !cfg.NoCache {
		res, ok, err := cache.Load(key)
		if err != nil {
			return Result{}, fmt.Errorf("load cache: %w", err)
		}
		if ok {
			return res, nil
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

	whisperBin := deps.WhisperCLI
	if whisperBin == "" {
		whisperBin = cfg.WhisperCLI
	}
	outPrefix := filepath.Join(tmpDir, "whisper")
	raw, err := RunWhisper(ctx, whisperBin, cfg.ModelPath, cfg.Lang, wavPath, outPrefix)
	if err != nil {
		return Result{}, err
	}

	res := ConvertWhisperOutput(cfg.MediaFile, cfg.Range.Start, end, raw)
	if !cfg.NoCache {
		if err := cache.Save(key, res); err != nil {
			return Result{}, fmt.Errorf("save cache: %w", err)
		}
	}
	return res, nil
}

func formatSecondsArg(s float64) string {
	return strconv.FormatFloat(s, 'f', -1, 64)
}

func withLibraryPath(env []string, dirs ...string) []string {
	var existing []string
	idx := -1
	for i, kv := range env {
		if strings.HasPrefix(kv, "LD_LIBRARY_PATH=") {
			idx = i
			val := strings.TrimPrefix(kv, "LD_LIBRARY_PATH=")
			if val != "" {
				existing = filepath.SplitList(val)
			}
			break
		}
	}
	seen := make(map[string]struct{}, len(existing))
	for _, p := range existing {
		seen[p] = struct{}{}
	}
	updated := append([]string(nil), existing...)
	for _, d := range dirs {
		if d == "" {
			continue
		}
		if _, ok := seen[d]; !ok {
			updated = append(updated, d)
			seen[d] = struct{}{}
		}
	}
	out := make([]string, len(env))
	copy(out, env)
	entry := "LD_LIBRARY_PATH=" + strings.Join(updated, string(filepath.ListSeparator))
	if idx >= 0 {
		out[idx] = entry
	} else {
		out = append(out, entry)
	}
	return out
}
