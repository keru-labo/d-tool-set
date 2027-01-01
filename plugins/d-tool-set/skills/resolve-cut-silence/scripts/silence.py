"""Plan synchronized ripple cuts for one untrimmed CFR source. Never edits Resolve."""
import argparse
import csv
import datetime
import json
import math
from fractions import Fraction
from pathlib import Path
import subprocess
import tempfile

import numpy as np


def quiet(path, channels, threshold):
    samples = np.memmap(path, dtype="<f4", mode="r")
    size = 240 * channels  # 20 ms at 12 kHz, all channels
    blocks = samples[:samples.size // size * size].reshape(-1, size)
    levels = 10 * np.log10(1e-15 + (blocks * blocks).mean(axis=1))
    if not np.isfinite(levels).all():
        raise ValueError("Invalid audio samples")
    return levels < threshold


def detect(mask, fps, minimum, pad):
    edges = np.flatnonzero(np.diff(np.r_[False, mask, False])).reshape(-1, 2)
    cuts = []
    for start, stop in edges[::-1]:
        a, b = float(start) / 50, float(stop) / 50
        if b - a < minimum:
            continue
        left = math.ceil((a + pad) * fps)
        right = math.floor((b - pad) * fps)
        if right > left:
            cuts.append((left, right))
    return cuts


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("source", type=Path)
    p.add_argument("--start", help="Starting HH:MM:SS:FF; defaults to source time 00:00:00:00")
    p.add_argument("--output", type=Path, help="Parent folder for results")
    p.add_argument("--tracks", type=int, nargs="+", required=True, help="1-based source audio streams")
    p.add_argument("--db", type=float, default=-50)
    p.add_argument("--minimum", type=float, default=1.2)
    p.add_argument("--pad", type=float, default=.3)
    p.add_argument("--project", help="Resolve project name for the duplicate workflow")
    p.add_argument("--timeline", help="Original timeline name")
    p.add_argument("--timeline-id", help="Original timeline GetUniqueId()")
    p.add_argument("--name", help="New timeline name, default SilenceCut_<source stem>")
    args = p.parse_args()
    target = (args.project, args.timeline, args.timeline_id)
    if (any(v is not None for v in target) or args.name is not None) and not all(target):
        p.error("Specify --project, --timeline and --timeline-id together")
    if args.timeline_id and args.start is None:
        p.error("Specify the actual timeline start with --start")
    if args.name == args.timeline and args.timeline:
        p.error("Choose a different timeline name")
    source = str(args.source.resolve(strict=True))
    streams = json.loads(subprocess.check_output(
        ["ffprobe", "-v", "error", "-show_streams", "-of", "json", source]))["streams"]
    videos = [x for x in streams if x["codec_type"] == "video" and not x.get("disposition",{}).get("attached_pic")]
    if len(videos) != 1:
        p.error("映像が1本の録画を指定してください。")
    video = videos[0]
    audio = [x for x in streams if x["codec_type"] == "audio"]
    fps = int(Fraction(video["r_frame_rate"]))
    if video.get("nb_frames"):
        total = int(video["nb_frames"])
    elif video.get("tags", {}).get("DURATION"):
        hh, mm, ss = video["tags"]["DURATION"].split(":")
        total = round((int(hh)*3600 + int(mm)*60 + float(ss) - float(video["start_time"])) * fps)
    elif video.get("duration"):
        total = round(float(video["duration"]) * fps)
    else:
        p.error("映像の長さを取得できません。")
    if not (1 <= fps <= 99 and total > 0 and -120 <= args.db < 0
            and 0 <= 2 * args.pad < args.minimum < math.inf):
        p.error("Invalid fps, duration, threshold or padding")
    h, m, s, f = map(int, (args.start or "00:00:00:00").split(":"))
    if not (0 <= h < 24 and 0 <= m < 60 and 0 <= s < 60 and 0 <= f < fps):
        p.error("Invalid timecode")
    base = ((h * 60 + m) * 60 + s) * fps + f
    if base + total >= 86400 * fps:
        p.error("Timecode wrap unsupported")

    def tc(frame):
        seconds, ff = divmod(frame, fps)
        minutes, ss = divmod(seconds, 60)
        hh, mm = divmod(minutes, 60)
        return f"{hh:02}:{mm:02}:{ss:02}:{ff:02}"

    if any(Fraction(video[k]) != fps for k in ("r_frame_rate", "avg_frame_rate")):
        p.error("Verify constant integer frame rate and timeline match")
    if len(set(args.tracks)) != len(args.tracks) or not all(1 <= n <= len(audio) for n in args.tracks):
        p.error("指定した音声ストリームがありません。--tracks で素材内の番号を指定してください。")
    print(f"{args.source.name}  {fps} fps  {tc(total)}  音声 {args.tracks} を解析中…", flush=True)
    cmd = ["ffmpeg", "-nostdin", "-v", "error", "-xerror", "-i", source]
    with tempfile.TemporaryDirectory() as tmp:
        files = []
        for n in args.tracks:
            stream = audio[n - 1]
            if abs(float(stream["start_time"]) - float(video["start_time"])) > min(.025, args.pad / 4):
                p.error("Check audio offset before editing")
            path = Path(tmp) / f"{n}.raw"
            files.append((path, stream["channels"]))
            cmd.extend(["-map", f"0:a:{n-1}", "-ar", "12000", "-f", "f32le", str(path)])
        subprocess.run(cmd, check=True)
        masks = [quiet(path, channels, args.db) for path, channels in files]
    if any(abs(len(x) / 50 - total / fps) > .08 for x in masks):
        p.error("Audio duration differs from timeline")
    length = min(min(map(len, masks)), total * 50 // fps)
    mask = np.logical_and.reduce([x[:length] for x in masks])
    if mask.all():
        p.error("No activity detected. Verify source tracks")
    remaining = total
    rows = []
    cuts = detect(mask, fps, args.minimum, args.pad)
    for i, (a, b) in enumerate(cuts, 1):
        remaining -= b - a
        rows.append([i, tc(base + a), tc(base + b - 1), b - a, tc(remaining)])
    plan = dict(source=source, start=tc(base), fps=fps, tracks=args.tracks, original=tc(total),
                          count=len(rows), final=tc(remaining), removed=tc(total-remaining),
                          columns=["index", "in", "out_inclusive", "frames", "expected_duration"],
                          cuts=rows)
    keep = [(a,b) for a,b in zip([0]+[end for _,end in reversed(cuts)],
                                  [start for start,_ in reversed(cuts)]+[total]) if a<b]
    assert sum(b-a for a,b in keep) == remaining
    commands = None
    if cuts and keep and args.timeline_id:
        if not all(a.get("channels")==2 for a in audio):
            p.error("Duplicate workflow needs stereo streams. Omit the Resolve options for analysis only.")
        name = args.name or "SilenceCut_" + args.source.stem
        params = dict(project=args.project, original=args.timeline, uid=args.timeline_id,
                      path=Path(source).as_posix(), name=name, tc=tc(base), fps=fps,
                      base=base, total=total, n=len(audio), expected=remaining, count=len(keep))
        commands = console_commands(params, keep, args.tracks)

    out = (args.output or args.source.resolve().parent) / (args.source.stem + datetime.datetime.now().strftime("_cuts_%Y%m%d_%H%M%S_%f"))
    out.mkdir(parents=True)
    (out/"plan.json").write_text(json.dumps(plan, ensure_ascii=False), encoding="utf-8")
    with (out/"cuts.csv").open("w", newline="", encoding="utf-8-sig") as file:
        writer = csv.writer(file)
        writer.writerow(["順序","開始TC","終了TC（含む）","削除フレーム","処理後の尺"])
        writer.writerows(rows)
    if commands is not None:
        ready, edit = commands
        (out/"preflight.lua").write_text(ready, encoding="utf-8")
        (out/"apply.lua").write_text(edit, encoding="utf-8")
    print(f"{len(rows)}か所  {tc(total)} → {tc(remaining)}  短縮 {tc(total-remaining)}")
    print(out.resolve())


def console_commands(params, keep, voices):
    def literal(value):
        if isinstance(value, str) and any(ord(c)<32 for c in value):
            raise ValueError("Control character in Lua parameter")
        return json.dumps(value, ensure_ascii=False)
    head = " ".join(f"local {k}={literal(v)}" for k,v in params.items())
    head += " local voices={" + ",".join(map(str, voices)) + "}"
    head += " local spans={" + ",".join(f"{{{a},{b}}}" for a,b in keep) + "}"
    body = Path(__file__).with_name("duplicate.lua").read_text(encoding="utf-8")
    body = " ".join(line.strip() for line in body.splitlines() if line.strip())
    return tuple(f"do local execute={flag} {head} {body} end" for flag in ("false","true"))


if __name__ == "__main__":
    main()
