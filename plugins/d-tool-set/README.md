# d-tool-set

Range-scoped audio transcription for computer-use editing agents.

Computer use gives an agent screenshots and GUI control, but no way to hear audio. When an editing decision depends on spoken words, this plugin transcribes only the target range as timestamped text. The agent avoids guessing from the screen or transcribing whole files.

- Skill instructions: [skills/transcribe/SKILL.md](skills/transcribe/SKILL.md)
- Companion CLI build and usage: [tools/transcribe/README.md](tools/transcribe/README.md)

## Installation

Install from the `keru-labo/d-tool-set` marketplace.

### Claude Code

```text
/plugin marketplace add keru-labo/d-tool-set
/plugin install d-tool-set@d-tool-set
```

### Codex

```shell
codex plugin marketplace add keru-labo/d-tool-set
codex plugin add d-tool-set@d-tool-set
```

After installing the plugin, install `ffmpeg` and `speech.cpp` (`speech`), then build the companion CLI by following [tools/transcribe/README.md](tools/transcribe/README.md). The CLI defaults to `speech.cpp` with `haas-ja-v1.5` and also supports `whisper.cpp` (`whisper-cli`) via `--backend whisper`.

## License

[MIT](LICENSE)
