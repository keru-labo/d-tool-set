package main

import (
	"fmt"
	"strings"
)

const maxEdgeSymbols = 5

func renderDepGraph(files []FileNode, edges []depEdge, scoped bool) string {
	if len(files) == 0 {
		return ""
	}

	idByFile := make(map[string]string, len(files))
	lines := make([]string, 0, 1+len(files)+len(edges))
	lines = append(lines, "graph LR")

	for i, file := range files {
		id := fmt.Sprintf("f%d", i)
		idByFile[file.Label] = id
		label := file.Label
		if scoped && !file.InDiff {
			label += " [影響]"
		}
		lines = append(lines, fmt.Sprintf("    %s[\"%s\"]", id, escapeMermaidLabel(label)))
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
		lines = append(lines, fmt.Sprintf("    %s -->|\"%s\"| %s", fromID, escapeMermaidEdgeLabel(label), toID))
	}

	return strings.Join(lines, "\n")
}

func renderClassDiagram(structs []structInfo, compositions []structRel, dependencies []structDep) string {
	if len(structs) == 0 {
		return ""
	}

	lines := []string{"classDiagram"}
	for _, st := range structs {
		if len(st.fields) == 0 && len(st.methods) == 0 {
			lines = append(lines, fmt.Sprintf("    class %s", st.className))
			continue
		}
		lines = append(lines, fmt.Sprintf("    class %s {", st.className))
		for _, f := range st.fields {
			lines = append(lines, fmt.Sprintf("        %s%s %s", visibilitySign(f.exported), f.typeStr, f.name))
		}
		for _, m := range st.methods {
			sig := fmt.Sprintf("%s%s(%s)", visibilitySign(m.exported), m.name, m.params)
			if m.returns != "" {
				sig += " " + m.returns
			}
			lines = append(lines, "        "+sig)
		}
		lines = append(lines, "    }")
	}

	for _, rel := range compositions {
		lines = append(lines, fmt.Sprintf("    %s *-- %s", rel.from, rel.to))
	}

	for _, dep := range dependencies {
		lines = append(lines, fmt.Sprintf("    %s ..> %s : %s", dep.from, dep.to, strings.Join(dep.labels, ", ")))
	}

	return strings.Join(lines, "\n")
}

func visibilitySign(exported bool) string {
	if exported {
		return "+"
	}
	return "-"
}

func formatEdgeSymbols(symbols []string) string {
	if len(symbols) <= maxEdgeSymbols {
		return strings.Join(symbols, ", ")
	}
	shown := maxEdgeSymbols - 1
	return fmt.Sprintf("%s, ... (+%d)", strings.Join(symbols[:shown], ", "), len(symbols)-shown)
}

func escapeMermaidLabel(s string) string {
	replacer := strings.NewReplacer(
		"\r", "",
		"\n", " ",
		"\"", "&quot;",
		"<", "&lt;",
		">", "&gt;",
	)
	return replacer.Replace(s)
}

func escapeMermaidEdgeLabel(s string) string {
	replacer := strings.NewReplacer(
		"\r", "",
		"\n", " ",
		"\"", "&quot;",
		"<", "&lt;",
		">", "&gt;",
		"|", "&#124;",
	)
	return replacer.Replace(s)
}
