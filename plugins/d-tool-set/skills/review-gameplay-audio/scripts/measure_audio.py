"""Measure one audio stream over a source-relative interval using FFmpeg."""

import argparse
import json
import math
import subprocess
from pathlib import Path


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path)
    parser.add_argument("--audio", type=int, default=0)
    parser.add_argument("--start", type=float, default=0)
    parser.add_argument("--end", type=float, required=True)
    args = parser.parse_args()
    if not args.source.is_file():
        parser.error("Source must be a local audio or video file")
    if args.audio < 0 or not all(math.isfinite(t) for t in (args.start, args.end)):
        parser.error("Use a nonnegative audio index and finite timestamps")
    if not 0 <= args.start < args.end:
        parser.error("Expected 0 <= start < end")

    interval = args.end - args.start
    filters = f"atrim=duration={interval:.6f},loudnorm=print_format=json"
    command = [
        "ffmpeg", "-hide_banner", "-nostdin", "-nostats",
        "-ss", f"{args.start:.6f}", "-i", str(args.source),
        "-map", f"0:a:{args.audio}", "-af", filters, "-f", "null", "-",
    ]
    try:
        result = subprocess.run(command, capture_output=True, encoding="utf-8", errors="replace")
    except OSError as error:
        parser.exit(1, f"FFmpeg could not start: {error}\n")
    if result.returncode:
        parser.exit(1, result.stderr)

    try:
        start = result.stderr.rindex("\n{") + 1
        stats, _ = json.JSONDecoder().raw_decode(result.stderr[start:])
        print(json.dumps({
            "audio_index": args.audio, "start": args.start, "end": args.end,
            "integrated_lufs": stats["input_i"], "true_peak_dbtp": stats["input_tp"],
        }))
    except (ValueError, KeyError):
        parser.exit(1, "FFmpeg returned no loudness measurements for this interval\n")


if __name__ == "__main__":
    main()
