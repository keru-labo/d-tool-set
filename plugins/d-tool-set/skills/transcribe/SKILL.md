---
name: transcribe
description: "Use when an editing decision depends on what is spoken in a specific range of an audio or video file and you cannot hear it, such as placing cuts, checking subtitles, or reviewing footage through computer use. Skip when the spoken content is already known, when an existing transcript covers the range, or when the decision depends on how the audio sounds (laughter intensity, pacing, pauses, emotion) rather than what words were spoken."
---

# Transcribe

Computer use gives you screenshots and GUI control, not audio. When an editing decision depends on spoken content, do not guess from waveforms or subtitles on screen. Transcribe only the smallest range that settles the question, then read the timestamped segments.

Whole-file transcription wastes time and context. Treat the specific range under review as the unit of work.

## Workflow

1. **Fix the source range.** Read the playhead timecode or in and out points from the screen, or take the range from the user's request. Convert timeline time to source-file time using the clip offset because the timeline clock and the source-file clock differ. If boundary words might sit near the cut, widen the range by 2 to 3 seconds on each side.
2. **Run the transcription tool.** Call the bundled CLI defined in the plugin contract:
   `<plugin-root>/tools/transcribe/<tool> <media-file> --start <time> --end <time> --lang <code>`
   The tool slices only the requested range and writes JSON to stdout. If the tool is not installed or exits with a non-zero status, read stderr, report the failure, and stop without guessing the spoken content.
3. **Read segments for timing and text for gist.** `segments[].start` and `segments[].end` are absolute timestamps in seconds relative to the source file. Use segment boundaries for cut points and subtitle placement, and use `text` only to grasp the overall content.
4. **Transcribe per-speaker files separately.** When the recording provides one audio file per speaker, run the tool on each file separately. This gives speaker attribution without a diarization step.
5. **Re-check after timing edits.** When an edit shifts clip timing, read the updated timecode from the screen and re-run the tool if the spoken boundary still matters. Repeated queries for the same range hit the local cache.

## Guardrails

- Do not treat a transcript as ground truth. Local ASR misrecognizes proper nouns, numbers, and homophones. Flag any word that looks suspect when it carries an editing decision.
- Do not judge delivery from text. Laughter intensity, pause weight, pacing, and emotional tone do not survive transcription. When the decision depends on how audio sounds rather than what words were spoken, say so and leave that call to a human listener.
- Do not transcribe an entire file "to be safe" when a narrow range answers the question.
- Do not guess or fill in spoken words when the tool is missing, fails, or returns empty segments. Report the missing evidence directly.
- Leave final pre-publish verification to a human listener. This skill informs editing decisions and does not replace a full listen.

## Final Response

Report the evidence behind your decision rather than the conclusion alone:

- Name the source file, the transcribed range, and any timeline-to-source offset applied.
- List the segment timestamps (`start` to `end`) you relied on.
- Flag words suspected of ASR misrecognition and note any audio-quality judgment left to a human listener.
- Do not report an edit as verified if the only check was the transcript.
