# d-tool-set

Senses an agent does not have, as small tools and skills.

Computer use gives an agent eyes (screenshots) and hands (GUI control), but no ears. This plugin adds the missing sense for video/audio editing work: pick a range of a media file and get its spoken content back as timestamped text.

## Skills

| Skill | What it does |
| --- | --- |
| `ear` | Hear what is said in a chosen range of an audio/video file. Fixes the range from the screen or the user's instruction, transcribes only that range with the bundled tool, and reads the result as evidence for editing decisions. |

## Tools

| Tool | Status |
| --- | --- |
| `tools/ear/` | The ear itself: slices a range from a source file with ffmpeg and transcribes it with a local whisper.cpp. Returns JSON segments in absolute source-file time. In preparation — the `ear` skill is written against this contract. Implementation language not yet chosen. |

## Layout

```
.claude-plugin/marketplace.json     distribution entry point
plugins/d-tool-set/
  .claude-plugin/plugin.json        plugin manifest
  skills/<name>/SKILL.md            one folder per skill
  tools/                            the small tools the skills call
```

Structure and skill style follow the conventions of poteto's pstack: one folder per skill, a description that states when to use the skill and when to skip it, a workflow, guardrails, and a final-response contract.
