package main

import (
	"fmt"
	"strings"
)

const maxEdgeSymbols = 5

var (
	mermaidLabelReplacer = strings.NewReplacer(
		"\r", "",
		"\n", " ",
		"\"", "&quot;",
		"<", "&lt;",
		">", "&gt;",
	)
	mermaidEdgeLabelReplacer = strings.NewReplacer(
		"\r", "",
		"\n", " ",
		"\"", "&quot;",
		"<", "&lt;",
		">", "&gt;",
		"|", "&#124;",
	)
)

func renderDepGraph(files []depFile, edges []depEdge, scoped bool) string {
	if len(files) == 0 {
		return ""
	}

	idByFile := make(map[string]string, len(files))
	lines := make([]string, 0, 1+len(files)+len(edges))
	lines = append(lines, "graph LR")

	for i, file := range files {
		id := fmt.Sprintf("f%d", i)
		idByFile[file.label] = id
		label := file.label
		if scoped && !file.inDiff {
			label += " [影響]"
		}
		lines = append(lines, fmt.Sprintf("    %s[\"%s\"]", id, mermaidLabelReplacer.Replace(label)))
	}

	for _, edge := range edges {
		fromID, okFrom := idByFile[edge.from]
		toID, okTo := idByFile[edge.to]
		if !okFrom || !okTo {
			continue
		}
		if len(edge.symbols) == 0 {
			lines = append(lines, fmt.Sprintf("    %s --> %s", fromID, toID))
			continue
		}
		label := formatEdgeSymbols(edge.symbols)
		lines = append(lines, fmt.Sprintf("    %s -->|\"%s\"| %s", fromID, mermaidEdgeLabelReplacer.Replace(label), toID))
	}

	return strings.Join(lines, "\n")
}

func formatEdgeSymbols(symbols []string) string {
	if len(symbols) <= maxEdgeSymbols {
		return strings.Join(symbols, ", ")
	}
	shown := maxEdgeSymbols - 1
	return fmt.Sprintf("%s, ... (+%d)", strings.Join(symbols[:shown], ", "), len(symbols)-shown)
}
