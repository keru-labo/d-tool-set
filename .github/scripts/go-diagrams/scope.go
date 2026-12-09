package main

import (
	"path"
	"sort"
	"strings"
)

func GenerateScopedReport(root string, changedFiles []string) (RepoReport, error) {
	cleanRoot, err := validateRoot(root)
	if err != nil {
		return RepoReport{}, err
	}

	changedSet := normalizeChangedGoPaths(changedFiles)
	if len(changedSet) == 0 {
		return RepoReport{Packages: []PackageReport{}}, nil
	}

	allowedDotDirs := collectAncestorDirs(changedSet)
	groups, err := discoverGroups(cleanRoot, allowedDotDirs)
	if err != nil {
		return RepoReport{}, err
	}

	report := RepoReport{
		Packages: make([]PackageReport, 0, len(groups)),
	}
	for _, g := range groups {
		inDiff := groupChangedLabels(g, changedSet)
		if len(inDiff) == 0 {
			continue
		}
		allEdges, err := prepareGroup(g)
		if err != nil {
			return RepoReport{}, err
		}
		scope := computeOneHopScope(inDiff, allEdges)
		scopedEdges := filterEdgesToScope(allEdges, scope)
		report.Packages = append(report.Packages, buildPackageReport(g, scopedEdges, scope, inDiff))
	}

	sort.Slice(report.Packages, func(i, j int) bool {
		return report.Packages[i].Dir < report.Packages[j].Dir
	})
	return report, nil
}

func normalizeChangedGoPaths(changedFiles []string) map[string]struct{} {
	out := make(map[string]struct{})
	for _, raw := range changedFiles {
		p := normalizeRepoPath(raw)
		if p == "" {
			continue
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			continue
		}
		if hasAlwaysIgnoredSegment(p) {
			continue
		}
		out[p] = struct{}{}
	}
	return out
}

func normalizeRepoPath(raw string) string {
	p := strings.ReplaceAll(raw, "\\", "/")
	for {
		if strings.HasPrefix(p, "/") {
			p = strings.TrimPrefix(p, "/")
			continue
		}
		if strings.HasPrefix(p, "./") {
			p = strings.TrimPrefix(p, "./")
			continue
		}
		break
	}
	if p == "" {
		return ""
	}
	p = path.Clean(p)
	if p == "." || strings.HasPrefix(p, "..") {
		return ""
	}
	return p
}

func hasAlwaysIgnoredSegment(slashPath string) bool {
	for _, seg := range strings.Split(slashPath, "/") {
		if isAlwaysIgnoredDir(seg) {
			return true
		}
	}
	return false
}

func collectAncestorDirs(paths map[string]struct{}) map[string]struct{} {
	ancestors := make(map[string]struct{})
	for p := range paths {
		dir := path.Dir(p)
		for dir != "." && dir != "/" && dir != "" {
			ancestors[dir] = struct{}{}
			next := path.Dir(dir)
			if next == dir {
				break
			}
			dir = next
		}
	}
	return ancestors
}

func groupChangedLabels(g *moduleGroup, changedSet map[string]struct{}) map[string]bool {
	inDiff := make(map[string]bool)
	for _, dir := range g.pkgDirs {
		for _, f := range g.pkgs[dir].files {
			if _, ok := changedSet[f.repoPath]; ok {
				inDiff[f.label] = true
			}
		}
	}
	return inDiff
}

func computeOneHopScope(inDiff map[string]bool, edges []depEdge) map[string]bool {
	scope := make(map[string]bool, len(inDiff))
	for label := range inDiff {
		scope[label] = true
	}
	for _, e := range edges {
		if inDiff[e.from] {
			scope[e.to] = true
		}
		if inDiff[e.to] {
			scope[e.from] = true
		}
	}
	return scope
}

func filterEdgesToScope(edges []depEdge, scope map[string]bool) []depEdge {
	filtered := make([]depEdge, 0, len(edges))
	for _, e := range edges {
		if scope[e.from] && scope[e.to] {
			filtered = append(filtered, e)
		}
	}
	return filtered
}
