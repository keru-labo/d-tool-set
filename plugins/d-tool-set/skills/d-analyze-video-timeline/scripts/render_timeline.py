"""Render timestamped video observations as a standalone HTML timeline."""

import argparse
import json
import math
from html import escape
from pathlib import Path


def seconds(value):
    if type(value) not in (int, float) or not math.isfinite(value) or value < 0:
        raise ValueError("Times must be finite, nonnegative numbers in seconds")
    return value


def timestamp(value):
    minutes, remainder = divmod(round(value * 1000), 60_000)
    whole, fraction = divmod(remainder, 1000)
    stamp = f"{minutes // 60:02}:{minutes % 60:02}:{whole:02}"
    return f"{stamp}.{fraction:03}" if fraction else stamp


def render(data):
    duration = seconds(data["duration"])
    title, coverage = escape(data["title"]), escape(data["coverage"])
    chapters, events = data["chapters"], data["events"]
    if not chapters or duration <= 0:
        raise ValueError("A positive duration and at least one chapter are required")
    times = [seconds(event["at"]) for event in events]
    if times != sorted(times) or any(at >= duration for at in times):
        raise ValueError("Events must be in order and within the video")

    boundary = event_index = 0
    bars, sections = [], []
    for number, chapter in enumerate(chapters, 1):
        start, end = seconds(chapter["start"]), seconds(chapter["end"])
        if start != boundary or not start < end <= duration:
            raise ValueError("Chapters must cover the video in order, without gaps or overlaps")
        boundary = end
        label, summary = escape(chapter["title"]), escape(chapter["summary"])
        span = f"{timestamp(start)}–{timestamp(end)}"
        bars.append(
            f'<a href="#chapter-{number}" style="flex-grow:{(end-start)/duration:.12g}" '
            f'aria-label="{number}. {label} {span}">{number}</a>'
        )
        entries = []
        while event_index < len(events) and times[event_index] < end:
            event = events[event_index]
            entries.append(
                f'<li><span class="time">{timestamp(times[event_index])}</span> '
                f'<strong>{escape(event["title"])}</strong><p>{escape(event["evidence"])}</p></li>'
            )
            event_index += 1
        listing = "<ul>" + "\n".join(entries) + "</ul>" if entries else ""
        sections.append(
            f'<section id="chapter-{number}"><h2>{number}. {label}</h2>'
            f'<p><span class="time">{span}</span>　{summary}</p>{listing}</section>'
        )
    if boundary != duration:
        raise ValueError("The last chapter must end at the video duration")

    ticks = "".join(f'<span style="left:{at / duration:.9%}"></span>' for at in times)
    markers = f'<div class="events" aria-hidden="true">{ticks}</div>' if ticks else ""
    legend = '<span class="legend">縦線はイベント</span>' if ticks else ""
    return f'''<!doctype html>
<html lang="ja"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>{title}</title><style>
  :root {{color-scheme:light dark;font:16px/1.6 system-ui,sans-serif}}
  body {{max-width:56rem;margin:auto;padding:1.25rem}}
  h1,h2,p {{margin:0 0 .5rem;overflow-wrap:anywhere}}
  h2 {{font-size:1.15rem}} .time {{font-variant-numeric:tabular-nums}}
  nav,.scale {{display:flex}} nav {{border-radius:.5rem;overflow:hidden}}
  nav a {{flex-basis:0;min-width:0;overflow:hidden;text-align:center;padding-block:.65rem;
    color:#fff;background:#175451;box-shadow:inset 1px 0 #ffffff70}}
  nav a:nth-child(even) {{background:#304e78}} nav a:focus-visible {{outline-offset:-3px}}
  .events {{position:relative;height:.55rem;border-bottom:1px solid GrayText;overflow:hidden}}
  .events span {{position:absolute;height:100%;border-left:2px solid currentColor}}
  .legend {{font-size:.85rem}}
  .scale {{justify-content:space-between;margin-block:.3rem 1rem}}
  section {{padding-block:1rem;border-top:1px solid GrayText}}
  section:target {{border-top:.2rem solid Highlight}} li {{margin-block:.5rem}} li p {{margin:0}}
</style><main>
<h1>{title}</h1><p>{coverage}</p>
<nav aria-label="章のタイムライン">{"".join(bars)}</nav>
{markers}
<p class="scale"><span class="time">00:00:00</span>{legend}<span class="time">{timestamp(duration)}</span></p>
{"".join(sections)}
</main></html>
'''


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("analysis", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    try:
        data = json.loads(args.analysis.read_text(encoding="utf-8-sig"))
        document = render(data)
        args.output.write_text(document, encoding="utf-8")
    except (OSError, ValueError, TypeError, KeyError) as error:
        parser.exit(1, f"{parser.prog}: {error}\n")


if __name__ == "__main__":
    main()
