# d-tool-set

Video analysis, editing, and publication review for computer-use agents.

Computer use gives an agent screenshots and GUI control, but no way to hear audio. When an editing decision depends on spoken words, this plugin transcribes only the target range as timestamped text. The agent avoids guessing from the screen or transcribing whole files.

Start with [d-mode](skills/d-mode/SKILL.md) for a multi-step task, such as `$d-mode この実況を公開用に整えて。見せ場と作戦の会話は残して。` It selects the relevant steps and loads their skills as needed, following the workflow approach in the [pstack guide](https://github.com/cursor/plugins/blob/main/pstack/docs/guide/02-poteto-mode.md).

- Transcribe a time range: [d-transcribe](skills/d-transcribe/SKILL.md)
- Organize video chapters and events in a visual timeline: [d-analyze-video-timeline](skills/d-analyze-video-timeline/SKILL.md)
- Companion CLI build and usage: [tools/transcribe/README.md](tools/transcribe/README.md)
- Find the speech tracks, plan silence cuts, and apply them to a duplicate Resolve timeline: [d-resolve-cut-silence](skills/d-resolve-cut-silence/SKILL.md)
- Add an opening or end card while keeping the Resolve timeline in sync: [d-resolve-add-op-endcard](skills/d-resolve-add-op-endcard/SKILL.md)
- Check publication risks and viewer experience in recorded gameplay: [d-review-gameplay-publication](skills/d-review-gameplay-publication/SKILL.md)

## Installation

Follow these four steps in order.

### 1. Install the plugin

Install from the `keru-labo/d-tool-set` marketplace.

Claude Code:

```text
/plugin marketplace add keru-labo/d-tool-set
/plugin install d-tool-set@d-tool-set
```

Codex:

```shell
codex plugin marketplace add keru-labo/d-tool-set
codex plugin add d-tool-set@d-tool-set
```

### 2. Install prerequisites

Install `ffmpeg`, `speech.cpp` (`speech`), and Go 1.24 or later.

- `ffmpeg`: run `brew install ffmpeg` on macOS, `sudo apt install ffmpeg` on Debian or Ubuntu, or `winget install Gyan.FFmpeg` on Windows. For other systems, see [ffmpeg.org/download.html](https://ffmpeg.org/download.html).
- `speech.cpp` (`speech`): run the installer for your OS, then open a new terminal and verify with `speech --version`.
  - macOS (Apple silicon) and Linux (x86-64): `curl -fsSL https://raw.githubusercontent.com/nyosegawa/speech.cpp/main/install.sh | sh`
  - Windows (x64, PowerShell): `irm https://raw.githubusercontent.com/nyosegawa/speech.cpp/main/install.ps1 | iex`
  - For Intel Macs or building from source, see [speech.cpp install docs](https://github.com/nyosegawa/speech.cpp/blob/main/docs/install.md).
- Go 1.24 or later: install from [go.dev/dl](https://go.dev/dl/) or your OS package manager, then verify with `go version`.

### 3. Build the companion CLI

Build `transcribe` from the repository root (or run `cd tools/transcribe` from the installed plugin directory):

```bash
cd plugins/d-tool-set/tools/transcribe
go build .
```

The command creates `./transcribe` (`.\transcribe.exe` on Windows). The `d-transcribe` skill resolves `transcribe` from `PATH` or from `../../tools/transcribe/transcribe` relative to `skills/d-transcribe/SKILL.md`. On macOS and Linux, building inside the installed plugin's `tools/transcribe` directory matches that relative path. On Windows, or when building from a separate checkout, add the binary directory to `PATH`.

### 4. Verify the installation

The first run downloads `haas-ja-v1.5` (0.68 GB) and `silero-vad` (1.2 MB) from Hugging Face. Expect tens of seconds to a few minutes depending on network speed, or fetch them ahead of time with `speech pull haas-ja-v1.5 silero-vad`.

Create a 2-second silent WAV file and run `transcribe`:

```bash
ffmpeg -hide_banner -loglevel error -y -f lavfi -i anullsrc=r=16000:cl=mono -t 2 /tmp/transcribe-check.wav
./transcribe /tmp/transcribe-check.wav --start 0 --end 2 --no-cache
```

The command exits with code `0` and prints one line of JSON:

```json
{"file":"/tmp/transcribe-check.wav","start":0,"end":2,"segments":[],"text":""}
```

On Windows (PowerShell), replace `/tmp/transcribe-check.wav` with `$env:TEMP\transcribe-check.wav` and `./transcribe` with `.\transcribe.exe`.

For CLI options, caching, Windows notes, and `whisper.cpp` (`--backend whisper`), see [tools/transcribe/README.md](tools/transcribe/README.md).

## Resolve Lua tests

Run from the repository root with Lua 5.1 or later. The tests use a mock Resolve API.

```sh
lua plugins/d-tool-set/skills/d-resolve-cut-silence/tests/resolve_test.lua
```

## License

[MIT](LICENSE)
