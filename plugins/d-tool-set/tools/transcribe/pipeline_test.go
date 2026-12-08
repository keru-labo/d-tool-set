package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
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
	found := false
	for _, kv := range env1 {
		if kv == "LD_LIBRARY_PATH=/opt/whisper/bin" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected LD_LIBRARY_PATH to be added, got %v", env1)
	}

	env2 := withLibraryPath([]string{"LD_LIBRARY_PATH=/usr/local/lib"}, "/opt/whisper/bin", "/usr/local/lib")
	if env2[0] != "LD_LIBRARY_PATH=/usr/local/lib:/opt/whisper/bin" {
		t.Errorf("LD_LIBRARY_PATH = %q, want deduped append", env2[0])
	}
}

func writeFakeWhisperScript(t *testing.T, dir, countFile string, exitCode int) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	scriptPath := filepath.Join(dir, "fake-whisper-cli")
	script := `#!/bin/sh
set -eu
count_file="` + countFile + `"
count=0
if [ -f "$count_file" ]; then
  count=$(cat "$count_file")
fi
count=$((count + 1))
printf '%s' "$count" > "$count_file"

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

if [ "` + strconv.Itoa(exitCode) + `" -ne 0 ]; then
  echo "simulated whisper failure" >&2
  exit ` + strconv.Itoa(exitCode) + `
fi

cat > "${out_prefix}.json" <<'EOF'
{"transcription":[{"offsets":{"from":0,"to":380},"text":" 言いた"},{"offsets":{"from":380,"to":1200},"text":"かった"}]}
EOF
`
	if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake whisper script: %v", err)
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

func TestPipelineWithFakeFFmpegVerifiesExactArgs(t *testing.T) {
	dir := t.TempDir()
	media := filepath.Join(dir, "input.wav")
	writeTestWAV(t, media, 16000, 16000*4)
	model := createDummyFile(t, dir, "model.bin")
	cacheDir := filepath.Join(dir, "cache")
	argsLog := filepath.Join(dir, "ffmpeg-args.txt")
	countFile := filepath.Join(dir, "whisper-count.txt")
	templateWAV := filepath.Join(dir, "template-2s.wav")
	writeTestWAV(t, templateWAV, 16000, 16000*2)

	fakeFFmpeg := filepath.Join(dir, "fake-ffmpeg")
	ffmpegScript := `#!/bin/sh
set -eu
printf '%s\n' "$@" > "` + argsLog + `"
last=""
for arg in "$@"; do
  last="$arg"
done
cp "` + templateWAV + `" "$last"
echo "ffmpeg stdout noise"
`
	if err := os.WriteFile(fakeFFmpeg, []byte(ffmpegScript), 0o755); err != nil {
		t.Fatal(err)
	}
	fakeWhisper := writeFakeWhisperScript(t, dir, countFile, 0)

	var stdout, stderr bytes.Buffer
	code := runWithDeps(
		context.Background(),
		[]string{media, "--start", "10", "--end", "15", "--model", model, "--whisper-cli", fakeWhisper, "--cache-dir", cacheDir},
		func(string) string { return "" },
		ExecDeps{FFmpegBin: fakeFFmpeg},
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf("runWithDeps failed (code %d): %s", code, stderr.String())
	}

	loggedArgsBytes, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatalf("read ffmpeg args log: %v", err)
	}
	gotArgs := strings.Split(strings.TrimSpace(string(loggedArgsBytes)), "\n")
	wantPrefix := []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-ss", "10",
		"-i", media,
		"-t", "5",
		"-vn", "-sn", "-dn", "-ar", "16000", "-ac", "1", "-c:a", "pcm_s16le",
	}
	if len(gotArgs) != len(wantPrefix)+1 {
		t.Fatalf("ffmpeg args = %q, want %d args", gotArgs, len(wantPrefix)+1)
	}
	for i, w := range wantPrefix {
		if gotArgs[i] != w {
			t.Errorf("ffmpeg arg[%d] = %q, want %q (all: %q)", i, gotArgs[i], w, gotArgs)
		}
	}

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

	var stdout2, stderr2 bytes.Buffer
	code = runWithDeps(
		context.Background(),
		[]string{media, "--model", model, "--whisper-cli", fakeWhisper, "--cache-dir", cacheDir},
		func(string) string { return "" },
		ExecDeps{FFmpegBin: fakeFFmpeg},
		&stdout2,
		&stderr2,
	)
	if code != 0 {
		t.Fatalf("default range runWithDeps failed (code %d): %s", code, stderr2.String())
	}
	loggedDefaultBytes, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatalf("read default ffmpeg args log: %v", err)
	}
	gotDefaultArgs := strings.Split(strings.TrimSpace(string(loggedDefaultBytes)), "\n")
	wantDefaultPrefix := []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-i", media,
		"-vn", "-sn", "-dn", "-ar", "16000", "-ac", "1", "-c:a", "pcm_s16le",
	}
	if len(gotDefaultArgs) != len(wantDefaultPrefix)+1 {
		t.Fatalf("default ffmpeg args = %q, want %d args", gotDefaultArgs, len(wantDefaultPrefix)+1)
	}
	for i, w := range wantDefaultPrefix {
		if gotDefaultArgs[i] != w {
			t.Errorf("default ffmpeg arg[%d] = %q, want %q", i, gotDefaultArgs[i], w)
		}
	}
}

func TestPipelineIntegrationRealFFmpegAndCache(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed in PATH")
	}

	t.Run("cache_lifecycle", func(t *testing.T) {
		dir := t.TempDir()
		media := filepath.Join(dir, "sample.wav")
		writeTestWAV(t, media, 16000, 16000*3)
		model := createDummyFile(t, dir, "ggml-test.bin")
		cacheDir := filepath.Join(dir, "cache")
		countFile := filepath.Join(dir, "count.txt")
		fakeWhisper := writeFakeWhisperScript(t, dir, countFile, 0)

		baseArgs := []string{
			media,
			"--start", "1",
			"--end", "2.5",
			"--model", model,
			"--whisper-cli", fakeWhisper,
			"--cache-dir", cacheDir,
		}

		var out1, err1 bytes.Buffer
		if code := run(baseArgs, func(string) string { return "" }, &out1, &err1); code != 0 {
			t.Fatalf("run 1 failed (code %d): %s", code, err1.String())
		}
		if got := readCount(t, countFile); got != 1 {
			t.Fatalf("after run 1, whisper count = %d, want 1", got)
		}
		var res1 Result
		if err := json.Unmarshal(out1.Bytes(), &res1); err != nil {
			t.Fatalf("run 1 stdout invalid JSON (%q): %v", out1.String(), err)
		}
		if res1.File != media || res1.Start != 1 || res1.End != 2.5 || res1.Text != "言いたかった" {
			t.Errorf("run 1 unexpected result: %+v", res1)
		}
		if len(res1.Segments) != 2 || res1.Segments[0].Start != 1 || res1.Segments[0].End != 1.38 {
			t.Errorf("run 1 unexpected segments: %+v", res1.Segments)
		}

		var out2, err2 bytes.Buffer
		if code := run(baseArgs, func(string) string { return "" }, &out2, &err2); code != 0 {
			t.Fatalf("run 2 failed (code %d): %s", code, err2.String())
		}
		if got := readCount(t, countFile); got != 1 {
			t.Fatalf("after cached run 2, whisper count = %d, want 1", got)
		}
		if out1.String() != out2.String() {
			t.Errorf("cached stdout mismatch:\nrun1: %s\nrun2: %s", out1.String(), out2.String())
		}

		var out3, err3 bytes.Buffer
		noCacheArgs := append(append([]string(nil), baseArgs...), "--no-cache")
		if code := run(noCacheArgs, func(string) string { return "" }, &out3, &err3); code != 0 {
			t.Fatalf("run 3 (--no-cache) failed (code %d): %s", code, err3.String())
		}
		if got := readCount(t, countFile); got != 2 {
			t.Fatalf("after --no-cache run 3, whisper count = %d, want 2", got)
		}

		future := time.Now().Add(10 * time.Second)
		if err := os.Chtimes(media, future, future); err != nil {
			t.Fatalf("chtimes: %v", err)
		}
		var out4, err4 bytes.Buffer
		if code := run(baseArgs, func(string) string { return "" }, &out4, &err4); code != 0 {
			t.Fatalf("run 4 (mtime changed) failed (code %d): %s", code, err4.String())
		}
		if got := readCount(t, countFile); got != 3 {
			t.Fatalf("after mtime change run 4, whisper count = %d, want 3", got)
		}

		writeTestWAV(t, media, 16000, 16000*4)
		if err := os.Chtimes(media, future, future); err != nil {
			t.Fatalf("restore mtime after size change: %v", err)
		}
		var out5, err5 bytes.Buffer
		if code := run(baseArgs, func(string) string { return "" }, &out5, &err5); code != 0 {
			t.Fatalf("run 5 (size changed) failed (code %d): %s", code, err5.String())
		}
		if got := readCount(t, countFile); got != 4 {
			t.Fatalf("after size change run 5, whisper count = %d, want 4", got)
		}
	})

	t.Run("omitted_end_uses_extracted_duration", func(t *testing.T) {
		dir := t.TempDir()
		media := filepath.Join(dir, "sample.wav")
		writeTestWAV(t, media, 16000, 16000*3)
		model := createDummyFile(t, dir, "ggml-test.bin")
		fakeWhisper := writeFakeWhisperScript(t, dir, filepath.Join(dir, "count.txt"), 0)

		var out, errBuf bytes.Buffer
		args := []string{
			media,
			"--start", "0.5",
			"--model", model,
			"--whisper-cli", fakeWhisper,
			"--cache-dir", filepath.Join(dir, "cache"),
		}
		if code := run(args, func(string) string { return "" }, &out, &errBuf); code != 0 {
			t.Fatalf("no --end run failed (code %d): %s", code, errBuf.String())
		}
		var res Result
		if err := json.Unmarshal(out.Bytes(), &res); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		if res.Start != 0.5 || res.End != 3.0 {
			t.Errorf("Start/End = %v/%v, want 0.5/3.0", res.Start, res.End)
		}
	})

	t.Run("start_past_eof_fails_with_empty_stdout", func(t *testing.T) {
		dir := t.TempDir()
		media := filepath.Join(dir, "sample.wav")
		writeTestWAV(t, media, 16000, 16000*3)
		model := createDummyFile(t, dir, "ggml-test.bin")
		fakeWhisper := writeFakeWhisperScript(t, dir, filepath.Join(dir, "count.txt"), 0)

		var out, errBuf bytes.Buffer
		args := []string{
			media,
			"--start", "10",
			"--model", model,
			"--whisper-cli", fakeWhisper,
			"--no-cache",
		}
		if code := run(args, func(string) string { return "" }, &out, &errBuf); code == 0 {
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
		dir := t.TempDir()
		media := filepath.Join(dir, "sample.wav")
		writeTestWAV(t, media, 16000, 16000*3)
		model := createDummyFile(t, dir, "ggml-test.bin")
		failingWhisper := writeFakeWhisperScript(t, filepath.Join(dir, "failbin"), filepath.Join(dir, "failcount.txt"), 2)

		var out, errBuf bytes.Buffer
		args := []string{
			media,
			"--model", model,
			"--whisper-cli", failingWhisper,
			"--no-cache",
		}
		if code := run(args, func(string) string { return "" }, &out, &errBuf); code == 0 {
			t.Fatalf("failing whisper-cli succeeded unexpectedly")
		}
		if out.Len() != 0 {
			t.Errorf("failure wrote to stdout: %q", out.String())
		}
		if !strings.Contains(errBuf.String(), "simulated whisper failure") {
			t.Errorf("stderr = %q, want stub error detail", errBuf.String())
		}
	})
}
