# d-tool-set

Range-scoped audio transcription for computer-use editing agents.

Computer use gives an agent screenshots and GUI control, but no way to hear audio. When a video or audio editing decision depends on what is spoken in a clip, this plugin lets the agent inspect only the target range as timestamped text instead of guessing from the screen or transcribing whole files.

## Status

This plugin is in its specification and skill-contract phase.

- The first skill (`transcribe`) is included under `skills/transcribe/SKILL.md`.
- The companion CLI (`tools/transcribe/`) is not yet implemented. Its input, output, and caching contract is defined in [../../SPEC.md](../../SPEC.md).
- The skill and tool name is settled as `transcribe`. Only the CLI implementation language remains undecided.

## Installation

Install from the `keru-labo/d-tool-set` marketplace. Because the companion CLI is not yet built, installing at this stage loads the skill instructions only.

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

## Components

### Skills

| Skill | Path | Purpose |
| --- | --- | --- |
| `transcribe` | `skills/transcribe/SKILL.md` | Transcribe only the chosen range of a media file when an editing decision depends on spoken content, and report timestamped segments with ASR caveats. |

### Planned tools

`tools/transcribe/` is planned for the next phase and does not exist yet. It will slice a requested range with `ffmpeg`, transcribe it with a local `whisper-cli`, cache results by source metadata and range, and emit absolute source-file timestamps as JSON on stdout.

## Plugin layout

```text
plugins/d-tool-set/
  .claude-plugin/plugin.json   Claude Code plugin manifest
  .codex-plugin/plugin.json    Codex plugin manifest
  LICENSE                      MIT license
  README.md                    Plugin documentation
  skills/
    transcribe/
      SKILL.md                 Range-scoped audio transcription skill
```

## License

[MIT](LICENSE)
