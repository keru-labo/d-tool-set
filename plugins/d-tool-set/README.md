# d-tool-set

Range-scoped audio transcription for computer-use editing agents.

Computer use gives an agent screenshots and GUI control, but no way to hear audio. When an editing decision depends on spoken words, this plugin transcribes only the target range as timestamped text. The agent avoids guessing from the screen or transcribing whole files.

- Skill instructions: [skills/transcribe/SKILL.md](skills/transcribe/SKILL.md)
- Organize video chapters and events in a visual timeline: [skills/analyze-video-timeline/SKILL.md](skills/analyze-video-timeline/SKILL.md)
- Companion CLI build and usage: [tools/transcribe/README.md](tools/transcribe/README.md)
- Find the speech tracks, plan silence cuts, and apply them to a duplicate Resolve timeline: [skills/resolve-cut-silence/SKILL.md](skills/resolve-cut-silence/SKILL.md)
- Add an opening or end card while keeping the Resolve timeline in sync: [skills/resolve-add-op-endcard/SKILL.md](skills/resolve-add-op-endcard/SKILL.md)
- Check publication risks and viewer experience in recorded gameplay: [skills/review-gameplay-publication/SKILL.md](skills/review-gameplay-publication/SKILL.md)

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

The command creates `./transcribe` (`.\transcribe.exe` on Windows). The skill resolves `transcribe` from `PATH` or from `../../tools/transcribe/transcribe` relative to `skills/transcribe/SKILL.md`. On macOS and Linux, building inside the installed plugin's `tools/transcribe` directory matches that relative path. On Windows, or when building from a separate checkout, add the binary directory to `PATH`.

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
lua plugins/d-tool-set/skills/resolve-cut-silence/tests/resolve_test.lua
```

## License

[MIT](LICENSE)
