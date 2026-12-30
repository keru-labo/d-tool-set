package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestConvertWhisperOutput(t *testing.T) {
	raw := whisperOutput{
		Transcription: []whisperItem{
			{Offsets: whisperOffsets{From: 0, To: 380}, Text: " 言いた"},
			{Offsets: whisperOffsets{From: 380, To: 900}, Text: "   "},
			{Offsets: whisperOffsets{From: 900, To: 1525}, Text: "かった"},
		},
	}

	res := ConvertWhisperOutput("/media/clip.mp4", 10.1, 15.0, raw)
	if res.File != "/media/clip.mp4" {
		t.Errorf("File = %q", res.File)
	}
	if res.Start != 10.1 || res.End != 15.0 {
		t.Errorf("Start/End = %v/%v, want 10.1/15.0", res.Start, res.End)
	}
	if res.Text != "言いたかった" {
		t.Errorf("Text = %q, want %q", res.Text, "言いたかった")
	}
	if len(res.Segments) != 2 {
		t.Fatalf("len(Segments) = %d, want 2", len(res.Segments))
	}
	if res.Segments[0] != (Segment{Start: 10.1, End: 10.48, Text: "言いた"}) {
		t.Errorf("Segments[0] = %+v", res.Segments[0])
	}
	if res.Segments[1] != (Segment{Start: 11.0, End: 11.625, Text: "かった"}) {
		t.Errorf("Segments[1] = %+v", res.Segments[1])
	}

	enRaw := whisperOutput{
		Transcription: []whisperItem{
			{Offsets: whisperOffsets{From: 0, To: 500}, Text: " Hello"},
			{Offsets: whisperOffsets{From: 500, To: 1000}, Text: " world."},
		},
	}
	enRes := ConvertWhisperOutput("/media/en.wav", 0, 1, enRaw)
	if enRes.Text != "Hello world." {
		t.Errorf("English Text = %q, want %q", enRes.Text, "Hello world.")
	}

	emptyRes := ConvertWhisperOutput("/media/empty.wav", 0, 2.0, whisperOutput{})
	data, err := json.Marshal(emptyRes)
	if err != nil {
		t.Fatalf("marshal empty result: %v", err)
	}
	if !strings.Contains(string(data), `"segments":[]`) {
		t.Errorf("empty segments JSON = %s, want \"segments\":[]", string(data))
	}
}

type wavFmtChunk struct {
	AudioFormat   uint16
	Channels      uint16
	SampleRate    uint32
	ByteRate      uint32
	BlockAlign    uint16
	BitsPerSample uint16
}

type wavExtraChunk struct {
	id   string
	body []byte
}

func writeTestWAV(t *testing.T, path string, sampleRate uint32, numSamples int, extraChunks ...wavExtraChunk) {
	t.Helper()
	const (
		pcmFormat     uint16 = 1
		monoChannels  uint16 = 1
		bitsPerSample uint16 = 16
		bytesPerFrame uint16 = bitsPerSample / 8 * monoChannels
		fmtChunkSize  uint32 = 16
	)

	var body bytes.Buffer
	body.WriteString("WAVE")

	body.WriteString("fmt ")
	_ = binary.Write(&body, binary.LittleEndian, fmtChunkSize)
	_ = binary.Write(&body, binary.LittleEndian, wavFmtChunk{
		AudioFormat:   pcmFormat,
		Channels:      monoChannels,
		SampleRate:    sampleRate,
		ByteRate:      sampleRate * uint32(bytesPerFrame),
		BlockAlign:    bytesPerFrame,
		BitsPerSample: bitsPerSample,
	})

	for _, c := range extraChunks {
		body.WriteString(c.id)
		_ = binary.Write(&body, binary.LittleEndian, uint32(len(c.body)))
		body.Write(c.body)
		if len(c.body)%2 == 1 {
			body.WriteByte(0)
		}
	}

	dataSize := uint32(numSamples) * uint32(bytesPerFrame)
	body.WriteString("data")
	_ = binary.Write(&body, binary.LittleEndian, dataSize)
	body.Write(make([]byte, dataSize))

	var file bytes.Buffer
	file.WriteString("RIFF")
	_ = binary.Write(&file, binary.LittleEndian, uint32(body.Len()))
	file.Write(body.Bytes())

	if err := os.WriteFile(path, file.Bytes(), 0o644); err != nil {
		t.Fatalf("write wav %s: %v", path, err)
	}
}

func TestReadWAVDuration(t *testing.T) {
	t.Run("plain_pcm16_mono", func(t *testing.T) {
		plain := filepath.Join(t.TempDir(), "plain.wav")
		writeTestWAV(t, plain, 16000, 16000*2)
		dur, err := ReadWAVDuration(plain)
		if err != nil {
			t.Fatalf("ReadWAVDuration plain error: %v", err)
		}
		if math.Abs(dur-2.0) > 1e-6 {
			t.Errorf("plain duration = %v, want 2.0", dur)
		}
	})

	t.Run("odd_length_list_chunk_padding", func(t *testing.T) {
		withList := filepath.Join(t.TempDir(), "list.wav")
		oddLengthListBody := []byte("INFOISFT\x05Lavf1")
		writeTestWAV(t, withList, 16000, 24000, wavExtraChunk{id: "LIST", body: oddLengthListBody})
		dur, err := ReadWAVDuration(withList)
		if err != nil {
			t.Fatalf("ReadWAVDuration with LIST error: %v", err)
		}
		if math.Abs(dur-1.5) > 1e-6 {
			t.Errorf("withList duration = %v, want 1.5", dur)
		}
	})

	t.Run("empty_data_chunk", func(t *testing.T) {
		emptyData := filepath.Join(t.TempDir(), "empty.wav")
		writeTestWAV(t, emptyData, 16000, 0)
		if _, err := ReadWAVDuration(emptyData); err == nil {
			t.Errorf("ReadWAVDuration with 0-byte data succeeded, want error")
		}
	})

	t.Run("invalid_header", func(t *testing.T) {
		bad := filepath.Join(t.TempDir(), "bad.wav")
		if err := os.WriteFile(bad, []byte("not a wav file at all"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadWAVDuration(bad); err == nil {
			t.Errorf("ReadWAVDuration on non-WAV succeeded, want error")
		}
	})
}

func TestWithLibraryPath(t *testing.T) {
	env1 := withLibraryPath([]string{"PATH=/usr/bin"}, "/opt/whisper/bin")
	if !slices.Contains(env1, "LD_LIBRARY_PATH=/opt/whisper/bin") {
		t.Errorf("expected LD_LIBRARY_PATH to be added, got %v", env1)
	}

	env2 := withLibraryPath([]string{"LD_LIBRARY_PATH=/usr/local/lib"}, "/opt/whisper/bin", "/usr/local/lib")
	if env2[0] != "LD_LIBRARY_PATH=/usr/local/lib:/opt/whisper/bin" {
		t.Errorf("LD_LIBRARY_PATH = %q, want deduped append", env2[0])
	}
}

func writeFakeWhisperScript(t *testing.T, dir, countFile string, exitCode int) string {
	t.Helper()
	var countBlock string
	if countFile != "" {
		countBlock = fmt.Sprintf(`count_file=%q
count=0
if [ -f "$count_file" ]; then
  count=$(cat "$count_file")
fi
count=$((count + 1))
printf '%%s' "$count" > "$count_file"
`, countFile)
	}
	scriptPath := filepath.Join(dir, "fake-whisper-cli")
	script := fmt.Sprintf(`#!/bin/sh
set -eu
%s
echo "noisy whisper stdout must never leak"
echo "noisy whisper stderr" >&2

out_prefix=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    -of)
      shift
      out_prefix="$1"
      ;;
  esac
  shift
done

if [ %d -ne 0 ]; then
  echo "simulated whisper failure" >&2
  exit %d
fi

cat > "${out_prefix}.json" <<'EOF'
{"transcription":[{"offsets":{"from":0,"to":380},"text":" 言いた"},{"offsets":{"from":380,"to":1200},"text":"かった"}]}
EOF
`, countBlock, exitCode, exitCode)
	if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake whisper script: %v", err)
	}
	return scriptPath
}

func writeFakeSpeechScript(t *testing.T, dir, name, countFile, argsLog, text string, exitCode int) string {
	t.Helper()
	var countBlock string
	if countFile != "" {
		countBlock = fmt.Sprintf(`count_file=%q
count=0
if [ -f "$count_file" ]; then
  count=$(cat "$count_file")
fi
count=$((count + 1))
printf '%%s' "$count" > "$count_file"
`, countFile)
	}
	var logLine string
	if argsLog != "" {
		logLine = fmt.Sprintf("printf '%%s\\n' \"$@\" > %q\n", argsLog)
	}
	if name == "" {
		name = "fake-speech"
	}
	if text == "" {
		text = "言いたかった"
	}
	scriptPath := filepath.Join(dir, name)
	script := fmt.Sprintf(`#!/bin/sh
set -eu
%s%secho "noisy speech stderr" >&2

if [ %d -ne 0 ]; then
  echo "simulated speech failure" >&2
  exit %d
fi

printf '{"file":"audio.wav","text":"%s","stop":"complete","segments":[{"start":0.0,"end":0.38,"text":"言いた"},{"start":0.38,"end":1.2,"text":"かった"}]}\n'
`, countBlock, logLine, exitCode, exitCode, text)
	if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake speech script: %v", err)
	}
	return scriptPath
}

func readCount(t *testing.T, countFile string) int {
	t.Helper()
	data, err := os.ReadFile(countFile)
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatalf("parse count %q: %v", string(data), err)
	}
	return n
}

func assertFFmpegArgs(t *testing.T, argsLog string, wantPrefix []string) {
	t.Helper()
	data, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatalf("read ffmpeg args log: %v", err)
	}
	got := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(got) != len(wantPrefix)+1 || !slices.Equal(got[:len(wantPrefix)], wantPrefix) {
		t.Errorf("ffmpeg args = %q, want prefix %q + output path", got, wantPrefix)
	}
}

func mustRunCLI(t *testing.T, args []string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := run(args, nil, &stdout, &stderr); code != 0 {
		t.Fatalf("run(%v) failed (code %d): %s", args, code, stderr.String())
	}
	return stdout.String()
}

type pipelineFixture struct {
	dir       string
	media     string
	model     string
	whisper   string
	countFile string
}

func newPipelineFixture(t *testing.T, whisperExit int, trackCount bool) pipelineFixture {
	t.Helper()
	dir := t.TempDir()
	media := filepath.Join(dir, "sample.wav")
	writeTestWAV(t, media, 16000, 16000*3)
	model := createDummyFile(t, dir, "ggml-test.bin")
	var countFile string
	if trackCount {
		countFile = filepath.Join(dir, "count.txt")
	}
	return pipelineFixture{
		dir:       dir,
		media:     media,
		model:     model,
		whisper:   writeFakeWhisperScript(t, dir, countFile, whisperExit),
		countFile: countFile,
	}
}

func writeFakeFFmpegScript(t *testing.T, dir, argsLog, templateWAV string) string {
	t.Helper()
	var logLine string
	if argsLog != "" {
		logLine = fmt.Sprintf("printf '%%s\\n' \"$@\" > %q\n", argsLog)
	}
	fakeFFmpeg := filepath.Join(dir, "fake-ffmpeg")
	ffmpegScript := fmt.Sprintf(`#!/bin/sh
set -eu
%slast=""
for arg in "$@"; do
  last="$arg"
done
cp %q "$last"
echo "ffmpeg stdout noise"
`, logLine, templateWAV)
	if err := os.WriteFile(fakeFFmpeg, []byte(ffmpegScript), 0o755); err != nil {
		t.Fatal(err)
	}
	return fakeFFmpeg
}

func TestPipelineWithFakeFFmpegVerifiesExactArgs(t *testing.T) {
	dir := t.TempDir()
	media := filepath.Join(dir, "input.wav")
	writeTestWAV(t, media, 16000, 16000*4)
	model := createDummyFile(t, dir, "model.bin")
	cacheDir := filepath.Join(dir, "cache")
	argsLog := filepath.Join(dir, "ffmpeg-args.txt")
	templateWAV := filepath.Join(dir, "template-2s.wav")
	writeTestWAV(t, templateWAV, 16000, 16000*2)

	fakeFFmpeg := writeFakeFFmpegScript(t, dir, argsLog, templateWAV)
	fakeWhisper := writeFakeWhisperScript(t, dir, "", 0)
	deps := ExecDeps{FFmpegBin: fakeFFmpeg}

	var stdout, stderr bytes.Buffer
	code := runWithDeps(
		context.Background(),
		[]string{media, "--backend", "whisper", "--start", "10", "--end", "15", "--model", model, "--whisper-cli", fakeWhisper, "--cache-dir", cacheDir},
		nil, deps, &stdout, &stderr,
	)
	if code != 0 {
		t.Fatalf("runWithDeps failed (code %d): %s", code, stderr.String())
	}

	assertFFmpegArgs(t, argsLog, []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-ss", "10",
		"-i", media,
		"-t", "5",
		"-vn", "-sn", "-dn", "-ar", "16000", "-ac", "1", "-c:a", "pcm_s16le",
	})

	var res Result
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("stdout is not valid JSON (%q): %v", stdout.String(), err)
	}
	if res.Start != 10 || res.End != 15 {
		t.Errorf("Result Start/End = %v/%v, want 10/15", res.Start, res.End)
	}
	if len(res.Segments) != 2 || res.Segments[0].Start != 10 || res.Segments[0].End != 10.38 || res.Segments[1].End != 11.2 {
		t.Errorf("unexpected segments: %+v", res.Segments)
	}
	if res.Text != "言いたかった" {
		t.Errorf("Text = %q, want %q", res.Text, "言いたかった")
	}

	stdout.Reset()
	stderr.Reset()
	code = runWithDeps(
		context.Background(),
		[]string{media, "--backend", "whisper", "--model", model, "--whisper-cli", fakeWhisper, "--cache-dir", cacheDir},
		nil, deps, &stdout, &stderr,
	)
	if code != 0 {
		t.Fatalf("default range runWithDeps failed (code %d): %s", code, stderr.String())
	}
	assertFFmpegArgs(t, argsLog, []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-i", media,
		"-vn", "-sn", "-dn", "-ar", "16000", "-ac", "1", "-c:a", "pcm_s16le",
	})

	speechArgsLog := filepath.Join(dir, "speech-args.txt")
	fakeSpeech := writeFakeSpeechScript(t, dir, "fake-speech", "", speechArgsLog, "speech default text", 0)
	stdout.Reset()
	stderr.Reset()
	code = runWithDeps(
		context.Background(),
		[]string{media, "--start", "10", "--end", "15", "--speech-cli", fakeSpeech, "--cache-dir", cacheDir},
		nil, deps, &stdout, &stderr,
	)
	if code != 0 {
		t.Fatalf("default speech runWithDeps failed (code %d): %s", code, stderr.String())
	}
	rawSpeechArgs, err := os.ReadFile(speechArgsLog)
	if err != nil {
		t.Fatalf("read speech args log: %v", err)
	}
	gotSpeechArgs := strings.Split(strings.TrimSpace(string(rawSpeechArgs)), "\n")
	wantSpeechPrefix := []string{
		"asr",
		"--vad", "silero-vad",
		"--timestamps",
		"--format", "json",
		"--language", "ja",
		"--",
		DefaultSpeechModel,
	}
	if len(gotSpeechArgs) != len(wantSpeechPrefix)+1 || !slices.Equal(gotSpeechArgs[:len(wantSpeechPrefix)], wantSpeechPrefix) {
		t.Errorf("speech args = %q, want prefix %q + wav path", gotSpeechArgs, wantSpeechPrefix)
	}
	var speechRes Result
	if err := json.Unmarshal(stdout.Bytes(), &speechRes); err != nil {
		t.Fatalf("speech stdout is not valid JSON (%q): %v", stdout.String(), err)
	}
	if speechRes.File != media || speechRes.Start != 10 || speechRes.End != 15 || speechRes.Text != "speech default text" {
		t.Errorf("unexpected speech result: %+v", speechRes)
	}
	if len(speechRes.Segments) != 2 || speechRes.Segments[0].Start != 10 || speechRes.Segments[0].End != 10.38 || speechRes.Segments[1].End != 11.2 {
		t.Errorf("unexpected speech segments: %+v", speechRes.Segments)
	}
}

func TestTranscribeRejectsUnsupportedBackend(t *testing.T) {
	dir := t.TempDir()
	media := filepath.Join(dir, "sample.wav")
	writeTestWAV(t, media, 16000, 16000)
	marker := filepath.Join(dir, "ffmpeg-ran")
	fakeFFmpeg := filepath.Join(dir, "fake-ffmpeg")
	script := fmt.Sprintf("#!/bin/sh\ntouch %q\nexit 1\n", marker)
	if err := os.WriteFile(fakeFFmpeg, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	for _, backend := range []Backend{"", "unknown"} {
		_, err := Transcribe(context.Background(), Config{
			MediaFile: media,
			Lang:      "ja",
			Backend:   backend,
			Model:     DefaultSpeechModel,
			CLI:       DefaultSpeechCLI,
			NoCache:   true,
		}, ExecDeps{FFmpegBin: fakeFFmpeg})
		if err == nil {
			t.Errorf("Transcribe with backend %q succeeded, want error", backend)
		}
		if _, statErr := os.Stat(marker); statErr == nil {
			t.Errorf("ffmpeg ran for invalid backend %q", backend)
		}
	}
}

func TestPipelineCacheSeparationAcrossBackendAndModel(t *testing.T) {
	fx := newPipelineFixture(t, 0, true)
	templateWAV := filepath.Join(fx.dir, "template-2s.wav")
	writeTestWAV(t, templateWAV, 16000, 16000*2)
	deps := ExecDeps{FFmpegBin: writeFakeFFmpegScript(t, fx.dir, "", templateWAV)}
	cacheDir := filepath.Join(fx.dir, "cache")

	speechCountFile := filepath.Join(fx.dir, "speech-count.txt")
	fakeSpeech := writeFakeSpeechScript(t, fx.dir, "fake-speech", speechCountFile, "", "from speech", 0)

	runJSON := func(args []string) Result {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := runWithDeps(context.Background(), args, nil, deps, &stdout, &stderr); code != 0 {
			t.Fatalf("runWithDeps(%v) failed (code %d): %s", args, code, stderr.String())
		}
		var res Result
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("invalid JSON (%q): %v", stdout.String(), err)
		}
		return res
	}

	speechModelAArgs := []string{fx.media, "--start", "1", "--end", "2.5", "--speech-cli", fakeSpeech, "--cache-dir", cacheDir}
	resSpeechA1 := runJSON(speechModelAArgs)
	if resSpeechA1.Text != "from speech" {
		t.Errorf("speech model A text = %q, want %q", resSpeechA1.Text, "from speech")
	}
	if got := readCount(t, speechCountFile); got != 1 {
		t.Fatalf("speech count after model A run 1 = %d, want 1", got)
	}

	runJSON(speechModelAArgs)
	if got := readCount(t, speechCountFile); got != 1 {
		t.Fatalf("speech count after model A cache hit = %d, want 1", got)
	}

	speechModelBArgs := []string{fx.media, "--start", "1", "--end", "2.5", "--model", "haas-ja-v1.5:q4_k", "--speech-cli", fakeSpeech, "--cache-dir", cacheDir}
	runJSON(speechModelBArgs)
	if got := readCount(t, speechCountFile); got != 2 {
		t.Fatalf("speech count after switching speech model = %d, want 2", got)
	}

	whisperArgs := []string{fx.media, "--backend", "whisper", "--start", "1", "--end", "2.5", "--model", fx.model, "--whisper-cli", fx.whisper, "--cache-dir", cacheDir}
	resWhisper := runJSON(whisperArgs)
	if resWhisper.Text != "言いたかった" {
		t.Errorf("whisper text = %q, want %q", resWhisper.Text, "言いたかった")
	}
	if got := readCount(t, fx.countFile); got != 1 {
		t.Fatalf("whisper count after backend switch = %d, want 1", got)
	}
	if got := readCount(t, speechCountFile); got != 2 {
		t.Fatalf("speech count changed during whisper run = %d, want 2", got)
	}

	runJSON(whisperArgs)
	if got := readCount(t, fx.countFile); got != 1 {
		t.Fatalf("whisper count after cache hit = %d, want 1", got)
	}

	runJSON(speechModelAArgs)
	if got := readCount(t, speechCountFile); got != 2 {
		t.Fatalf("speech model A cache was evicted by other entries: count = %d, want 2", got)
	}
}

func TestPipelineCacheJSONRoundTripAndInvalidEntries(t *testing.T) {
	fx := newPipelineFixture(t, 0, true)
	templateWAV := filepath.Join(fx.dir, "template-2s.wav")
	writeTestWAV(t, templateWAV, 16000, 16000*2)
	deps := ExecDeps{FFmpegBin: writeFakeFFmpegScript(t, fx.dir, "", templateWAV)}

	cacheDir := filepath.Join(fx.dir, "cache")
	end := 3.0
	cfg := Config{
		MediaFile: fx.media,
		Range:     TimeRange{Start: 1.0, End: &end},
		Lang:      "ja",
		Backend:   BackendWhisper,
		Model:     fx.model,
		CLI:       fx.whisper,
		CacheDir:  cacheDir,
	}

	res1, err := Transcribe(context.Background(), cfg, deps)
	if err != nil {
		t.Fatalf("first Transcribe error: %v", err)
	}
	if got := readCount(t, fx.countFile); got != 1 {
		t.Fatalf("after first run, whisper count = %d, want 1", got)
	}

	info, err := os.Stat(fx.media)
	if err != nil {
		t.Fatalf("stat media: %v", err)
	}
	key := ComputeCacheKey(CacheKeyInput{
		File:    cfg.MediaFile,
		Size:    info.Size(),
		ModUnix: info.ModTime().UnixNano(),
		Start:   cfg.Range.Start,
		End:     cfg.Range.End,
		Lang:    cfg.Lang,
		Backend: cfg.Backend,
		Model:   cfg.Model,
	})
	cachePath := FileCache{Dir: cacheDir}.Path(key)
	raw, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatalf("read cache file: %v", err)
	}
	if !bytes.HasSuffix(raw, []byte("\n")) {
		t.Errorf("cached JSON missing trailing newline: %q", raw)
	}
	var decoded Result
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal cached JSON: %v", err)
	}
	if decoded.File != res1.File || decoded.Start != res1.Start || decoded.End != res1.End || decoded.Text != res1.Text || !slices.Equal(decoded.Segments, res1.Segments) {
		t.Fatalf("cached JSON mismatch: got %+v, want %+v", decoded, res1)
	}

	res2, err := Transcribe(context.Background(), cfg, deps)
	if err != nil {
		t.Fatalf("cached Transcribe error: %v", err)
	}
	if got := readCount(t, fx.countFile); got != 1 {
		t.Fatalf("after cache hit, whisper count = %d, want 1", got)
	}
	if res2.File != res1.File || res2.Start != res1.Start || res2.End != res1.End || res2.Text != res1.Text || !slices.Equal(res2.Segments, res1.Segments) {
		t.Fatalf("cache hit mismatch: got %+v, want %+v", res2, res1)
	}

	legacyJSON := fmt.Sprintf("{\"file\":%q,\"start\":1,\"end\":3,\"text\":\"cached\"}\n", fx.media)
	if err := os.WriteFile(cachePath, []byte(legacyJSON), 0o644); err != nil {
		t.Fatalf("write legacy cache JSON: %v", err)
	}
	legacyRes, err := Transcribe(context.Background(), cfg, deps)
	if err != nil {
		t.Fatalf("legacy cached Transcribe error: %v", err)
	}
	if got := readCount(t, fx.countFile); got != 1 {
		t.Fatalf("after legacy cache hit, whisper count = %d, want 1", got)
	}
	if legacyRes.Text != "cached" || legacyRes.Segments == nil || len(legacyRes.Segments) != 0 {
		t.Fatalf("legacy cache result = %+v, want text=cached and non-nil empty segments", legacyRes)
	}
	encodedLegacy, err := json.Marshal(legacyRes)
	if err != nil {
		t.Fatalf("marshal legacy result: %v", err)
	}
	if !strings.Contains(string(encodedLegacy), `"segments":[]`) {
		t.Errorf("legacy result JSON = %s, want \"segments\":[]", encodedLegacy)
	}

	for i, invalid := range []string{"{corrupt", "{}"} {
		wantCount := i + 2
		if err := os.WriteFile(cachePath, []byte(invalid), 0o644); err != nil {
			t.Fatalf("write invalid cache %q: %v", invalid, err)
		}
		rebuilt, err := Transcribe(context.Background(), cfg, deps)
		if err != nil {
			t.Fatalf("Transcribe after invalid cache %q error: %v", invalid, err)
		}
		if got := readCount(t, fx.countFile); got != wantCount {
			t.Fatalf("after invalid cache %q, whisper count = %d, want %d", invalid, got, wantCount)
		}
		if rebuilt.Text != res1.Text || !slices.Equal(rebuilt.Segments, res1.Segments) {
			t.Fatalf("rebuilt result after %q mismatch: got %+v, want %+v", invalid, rebuilt, res1)
		}
		if _, err := Transcribe(context.Background(), cfg, deps); err != nil {
			t.Fatalf("Transcribe after cache repair (%q) error: %v", invalid, err)
		}
		if got := readCount(t, fx.countFile); got != wantCount {
			t.Fatalf("after cache repair (%q), whisper count = %d, want %d", invalid, got, wantCount)
		}
	}
}

func TestPipelineIntegrationRealFFmpegAndCache(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed in PATH")
	}

	t.Run("cache_lifecycle", func(t *testing.T) {
		fx := newPipelineFixture(t, 0, true)
		baseArgs := []string{
			fx.media,
			"--backend", "whisper",
			"--start", "1",
			"--end", "2.5",
			"--model", fx.model,
			"--whisper-cli", fx.whisper,
			"--cache-dir", filepath.Join(fx.dir, "cache"),
		}

		out1 := mustRunCLI(t, baseArgs)
		if got := readCount(t, fx.countFile); got != 1 {
			t.Fatalf("after run 1, whisper count = %d, want 1", got)
		}
		var res1 Result
		if err := json.Unmarshal([]byte(out1), &res1); err != nil {
			t.Fatalf("run 1 stdout invalid JSON (%q): %v", out1, err)
		}
		if res1.File != fx.media || res1.Start != 1 || res1.End != 2.5 || res1.Text != "言いたかった" {
			t.Errorf("run 1 unexpected result: %+v", res1)
		}
		if len(res1.Segments) != 2 || res1.Segments[0].Start != 1 || res1.Segments[0].End != 1.38 {
			t.Errorf("run 1 unexpected segments: %+v", res1.Segments)
		}

		out2 := mustRunCLI(t, baseArgs)
		if got := readCount(t, fx.countFile); got != 1 {
			t.Fatalf("after cached run 2, whisper count = %d, want 1", got)
		}
		if out1 != out2 {
			t.Errorf("cached stdout mismatch:\nrun1: %s\nrun2: %s", out1, out2)
		}

		noCacheArgs := append(slices.Clone(baseArgs), "--no-cache")
		mustRunCLI(t, noCacheArgs)
		if got := readCount(t, fx.countFile); got != 2 {
			t.Fatalf("after --no-cache run 3, whisper count = %d, want 2", got)
		}

		future := time.Now().Add(10 * time.Second)
		if err := os.Chtimes(fx.media, future, future); err != nil {
			t.Fatalf("chtimes: %v", err)
		}
		mustRunCLI(t, baseArgs)
		if got := readCount(t, fx.countFile); got != 3 {
			t.Fatalf("after mtime change run 4, whisper count = %d, want 3", got)
		}

		writeTestWAV(t, fx.media, 16000, 16000*4)
		if err := os.Chtimes(fx.media, future, future); err != nil {
			t.Fatalf("restore mtime after size change: %v", err)
		}
		mustRunCLI(t, baseArgs)
		if got := readCount(t, fx.countFile); got != 4 {
			t.Fatalf("after size change run 5, whisper count = %d, want 4", got)
		}
	})

	t.Run("omitted_end_uses_extracted_duration", func(t *testing.T) {
		fx := newPipelineFixture(t, 0, false)
		out := mustRunCLI(t, []string{
			fx.media,
			"--backend", "whisper",
			"--start", "0.5",
			"--model", fx.model,
			"--whisper-cli", fx.whisper,
			"--cache-dir", filepath.Join(fx.dir, "cache"),
		})
		var res Result
		if err := json.Unmarshal([]byte(out), &res); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		if res.Start != 0.5 || res.End != 3.0 {
			t.Errorf("Start/End = %v/%v, want 0.5/3.0", res.Start, res.End)
		}
	})

	t.Run("start_past_eof_fails_with_empty_stdout", func(t *testing.T) {
		fx := newPipelineFixture(t, 0, false)
		var out, errBuf bytes.Buffer
		args := []string{fx.media, "--backend", "whisper", "--start", "10", "--model", fx.model, "--whisper-cli", fx.whisper, "--no-cache"}
		if code := run(args, nil, &out, &errBuf); code == 0 {
			t.Fatalf("--start past EOF succeeded unexpectedly: stdout=%s", out.String())
		}
		if out.Len() != 0 {
			t.Errorf("failure wrote to stdout: %q", out.String())
		}
		if errBuf.Len() == 0 {
			t.Errorf("failure wrote nothing to stderr")
		}
	})

	t.Run("failing_whisper_leaves_stdout_empty", func(t *testing.T) {
		fx := newPipelineFixture(t, 2, false)
		var out, errBuf bytes.Buffer
		args := []string{fx.media, "--backend", "whisper", "--model", fx.model, "--whisper-cli", fx.whisper, "--no-cache"}
		if code := run(args, nil, &out, &errBuf); code == 0 {
			t.Fatalf("failing whisper-cli succeeded unexpectedly")
		}
		if out.Len() != 0 {
			t.Errorf("failure wrote to stdout: %q", out.String())
		}
		if !strings.Contains(errBuf.String(), "simulated whisper failure") {
			t.Errorf("stderr = %q, want stub error detail", errBuf.String())
		}
	})

	t.Run("speech_default_end_to_end_and_cache", func(t *testing.T) {
		dir := t.TempDir()
		media := filepath.Join(dir, "sample.wav")
		writeTestWAV(t, media, 16000, 16000*3)
		countFile := filepath.Join(dir, "speech-count.txt")
		fakeSpeech := writeFakeSpeechScript(t, dir, "fake-speech", countFile, "", "言いたかった", 0)
		cacheDir := filepath.Join(dir, "cache")

		out1 := mustRunCLI(t, []string{
			media,
			"--start", "0.5",
			"--speech-cli", fakeSpeech,
			"--cache-dir", cacheDir,
		})
		if got := readCount(t, countFile); got != 1 {
			t.Fatalf("after speech run 1, count = %d, want 1", got)
		}
		var res Result
		if err := json.Unmarshal([]byte(out1), &res); err != nil {
			t.Fatalf("invalid JSON (%q): %v", out1, err)
		}
		if res.File != media || res.Start != 0.5 || res.End != 3.0 || res.Text != "言いたかった" {
			t.Errorf("unexpected speech result: %+v", res)
		}
		if len(res.Segments) != 2 || res.Segments[0].Start != 0.5 || res.Segments[0].End != 0.88 || res.Segments[1].End != 1.7 {
			t.Errorf("unexpected speech segments: %+v", res.Segments)
		}

		out2 := mustRunCLI(t, []string{
			media,
			"--start", "0.5",
			"--speech-cli", fakeSpeech,
			"--cache-dir", cacheDir,
		})
		if got := readCount(t, countFile); got != 1 {
			t.Fatalf("after speech cache hit, count = %d, want 1", got)
		}
		if out1 != out2 {
			t.Errorf("cached speech stdout mismatch:\nrun1: %s\nrun2: %s", out1, out2)
		}
	})

	t.Run("failing_speech_leaves_stdout_empty", func(t *testing.T) {
		dir := t.TempDir()
		media := filepath.Join(dir, "sample.wav")
		writeTestWAV(t, media, 16000, 16000*2)
		fakeSpeech := writeFakeSpeechScript(t, dir, "fake-speech-fail", "", "", "", 3)

		var out, errBuf bytes.Buffer
		args := []string{media, "--speech-cli", fakeSpeech, "--no-cache"}
		if code := run(args, nil, &out, &errBuf); code == 0 {
			t.Fatalf("failing speech succeeded unexpectedly")
		}
		if out.Len() != 0 {
			t.Errorf("failure wrote to stdout: %q", out.String())
		}
		if !strings.Contains(errBuf.String(), "simulated speech failure") {
			t.Errorf("stderr = %q, want stub error detail", errBuf.String())
		}
	})
}
