---
name: ear
description: "Use when an editing decision depends on what is said in a specific range of an audio/video file and you cannot hear it — driving an editor by computer use, reviewing footage, placing cuts or subtitles. Skip when the content of the range is already known, when a full-file transcript already exists and covers the range, or when the decision depends on how the audio sounds (laughter, energy, timing, emotion) rather than what is said."
---

# Ear

Computer use gives you eyes and hands: screenshots and GUI control. It does not give you ears. When a decision depends on the spoken content of a segment, do not guess from the picture — transcribe that segment and read it.

Transcribe the smallest range that settles the question. Whole-file transcription is waste; the range you are deciding about is the unit of work.

## Workflow

1. **Fix the range.** Read the playhead timecode or the in/out points from the screen, or take the range from the user's instruction. Convert between timeline time and source-file time with the clip's offset — they are not the same clock.
2. **Transcribe the range.** Run the bundled tool:
   `<plugin-root>/tools/ear/ear <media-file> --start <t> --end <t> --lang <code>`
   It slices the range from the source file and returns JSON. When in doubt about the exact boundary, widen the range by 2–3 seconds on each side; edge words are where mistakes happen.
3. **Read the segments, not just the text.** `segments[].start / end` are absolute times in the source file. Use them for cut points and subtitle timing; use `text` only to grasp the content.
4. **Exploit per-speaker sources.** If the material is recorded per speaker (e.g. separate call tracks), transcribe each file separately. You get speaker attribution for free, with no diarization step.
5. **Act, then re-check.** After an edit that shifts timing, re-read the affected range from the screen and, if the spoken content matters, re-run the tool. Re-runs of the same range are cached and cheap.

## Guardrails

- Do not present a transcript as ground truth. ASR mishears proper nouns, numbers, and homophones; treat those as suspects and flag them when they carry the decision.
- Text cannot carry how audio sounds. Laughter's energy, a pause's weight, emotional tone — none of it survives transcription. If the decision depends on those, say so and leave the final call to a human listen.
- Never transcribe a whole file "to be safe" when a range answers the question. It burns time and context for no signal.
- Pre-publish verification is a human ear's job. This skill informs editing decisions; it does not replace the final listen.

## Final Response

Report what you heard as evidence: the range you transcribed, the segment times you relied on, and any words you suspect are misrecognized. Do not report an edit as verified if the only check was the transcript.
