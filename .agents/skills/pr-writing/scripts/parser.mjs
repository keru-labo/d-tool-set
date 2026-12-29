const FENCE_OPEN_RE = /^ {0,3}(`{3,}|~{3,})(.*)$/;
const FENCE_CLOSE_RE = /^ {0,3}(`{3,}|~{3,})[ \t]*$/;
const HEADING_RE = /^ {0,3}(#{1,6})[ \t]+(.+?)(?:[ \t]+#+)?[ \t]*$/;
const STACK_FOOTER_RE = /(?:^|\n)---[ \t]*\n+(?:次に見る\s*PR\b|スタック先端)[\s\S]*$/;

export function parseSections(body) {
  const lines = body.replace(/\r\n?/g, "\n").split("\n");
  let fence = null;
  let hasLeadingContent = false;
  const headings = [];
  const otherHeadings = [];
  const plainLines = [];

  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    if (fence) {
      const close = line.match(FENCE_CLOSE_RE);
      if (close && close[1][0] === fence.char && close[1].length >= fence.length) {
        fence = null;
      } else if (headings.length > 0 && line.trim() !== "") {
        headings[headings.length - 1].hasFencedContent = true;
      }
      continue;
    }

    const open = line.match(FENCE_OPEN_RE);
    if (open && !(open[1][0] === "`" && open[2].includes("`"))) {
      fence = { char: open[1][0], length: open[1].length, line: i + 1 };
      plainLines.push("");
      if (headings.length === 0) {
        hasLeadingContent = true;
      }
      continue;
    }

    plainLines.push(line);
    const heading = line.match(HEADING_RE);
    if (heading) {
      const level = heading[1].length;
      const title = heading[2].trim();
      if (level === 2) {
        headings.push({ level, title, line: i + 1, bodyLines: [], hasFencedContent: false });
        continue;
      }
      otherHeadings.push({ level, title, line: i + 1 });
    }
    if (headings.length > 0) {
      headings[headings.length - 1].bodyLines.push(line);
    } else if (line.trim() !== "") {
      hasLeadingContent = true;
    }
  }

  return {
    headings: headings.map((h, idx) => {
      let raw = h.bodyLines.join("\n");
      if (idx === headings.length - 1) {
        raw = raw.replace(STACK_FOOTER_RE, "");
      }
      const content = raw.trim();
      return {
        level: h.level,
        title: h.title,
        line: h.line,
        content,
        hasFencedContent: h.hasFencedContent,
        hasAnyContent: content.length > 0 || h.hasFencedContent,
      };
    }),
    otherHeadings,
    hasLeadingContent,
    textOutsideFences: plainLines.join("\n"),
    unclosedFenceLine: fence ? fence.line : null,
  };
}
