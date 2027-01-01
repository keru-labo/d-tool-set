"""Read-only comparison of two offline Resolve project snapshots."""
import argparse
from contextlib import closing
from pathlib import Path, PureWindowsPath
import sqlite3


def read(path):
    uri = path.resolve(strict=True).as_uri() + "?mode=ro&immutable=1"
    sql = """SELECT i.Sm2TiItem_id, i.Start, i.Duration, t.Sequence, t.Type,
             i.Sm2TiTrack_id, i."In", i.MediaTrackIdx, i.MediaFilePath
             FROM Sm2TiItem i LEFT JOIN Sm2TiTrack t
             ON t.Sm2TiTrack_id = i.Sm2TiTrack_id"""
    with closing(sqlite3.connect(uri, uri=True)) as db:
        rows = {}
        for uid, start, duration, seq, kind, track, offset, channel, source in db.execute(sql):
            if not uid or uid in rows or not seq:
                raise ValueError("Ambiguous clip or sequence")
            rows[uid] = (int(start), int(duration), seq, kind, track, offset, channel, source)
        return rows


def check(a, b, op, end):
    extra = [b[k] for k in b.keys() - a.keys()]
    names = [n for n in (op, end) if n]
    if not names or len(extra) != 2 * len(names) or len({r[2] for r in extra}) != 1:
        raise ValueError("Unexpected number of clips or sequences")
    seq = extra[0][2]
    body = [r for r in a.values() if r[2] == seq]
    left = min(r[0] for r in body)
    right = max(r[0] + r[1] for r in body)
    shift = 0
    tracks = {}
    for side, name in (("OP", op), ("End", end)):
        if not name:
            continue
        start = left if side == "OP" else right + shift
        pair = [r for r in extra if r[0] == start and PureWindowsPath(r[-1] or "").name.casefold() == name.casefold()]
        if len(pair) != 2 or {r[3] for r in pair} != {0, 1} or pair[0][1] != pair[1][1] or pair[0][1] <= 0 or pair[0][-1] != pair[1][-1]:
            raise ValueError(f"{side} audio/video pair mismatch")
        for r in pair:
            if tracks.setdefault(r[3], r[4]) != r[4]:
                raise ValueError("Track mismatch")
        if side == "OP":
            shift = pair[0][1]
    for uid, row in a.items():
        delta = shift if row[2] == seq else 0
        if b.get(uid) != (row[0] + delta, *row[1:]):
            raise ValueError(f"Missing or changed clip {uid}")
    print(f"Verified {len(body)} existing clips, shift {shift} frames, {len(extra)} new items.")


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("before", type=Path)
    p.add_argument("after", type=Path)
    p.add_argument("--op")
    p.add_argument("--end")
    args = p.parse_args()
    try:
        check(read(args.before), read(args.after), args.op, args.end)
    except (sqlite3.Error, OSError, ValueError, TypeError) as exc:
        p.error(str(exc))
