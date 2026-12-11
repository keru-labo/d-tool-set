package main

import (
	"path"
	"slices"
	"strings"
)

func GenerateScopedReport(root string, changedFiles []string) (RepoReport, error) {
	changedSet := normalizeChangedGoPaths(changedFiles)
	if len(changedSet) == 0 {
		if _, err := validateRoot(root); err != nil {
			return RepoReport{}, err
		}
		return RepoReport{Packages: []PackageReport{}}, nil
	}
	return collectRepoReport(root, collectAncestorDirs(changedSet), func(g *moduleGroup) (PackageReport, bool, error) {
		inDiff := groupChangedLabels(g, changedSet)
		if len(inDiff) == 0 {
			return PackageReport{}, false, nil
		}
		edges, err := prepareGroup(g)
		if err != nil {
			return PackageReport{}, false, err
		}
		scope := computeOneHopScope(inDiff, edges)
		return buildPackageReport(g, filterEdgesToScope(edges, scope), scope, inDiff), true, nil
	})
}

func normalizeChangedGoPaths(changedFiles []string) map[string]struct{} {
	out := make(map[string]struct{})
	for _, raw := range changedFiles {
		p := normalizeRepoPath(raw)
		if p == "" || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			continue
		}
		if slices.ContainsFunc(strings.Split(p, "/"), isAlwaysIgnoredDir) {
			continue
		}
		out[p] = struct{}{}
	}
	return out
}

func normalizeRepoPath(raw string) string {
	p := strings.TrimLeft(strings.ReplaceAll(raw, "\\", "/"), "/")
	p = path.Clean(p)
	if p == "." || strings.HasPrefix(p, "..") {
		return ""
	}
	return p
}

func collectAncestorDirs(paths map[string]struct{}) map[string]struct{} {
	ancestors := make(map[string]struct{})
	for p := range paths {
		for dir := path.Dir(p); dir != "." && dir != "/" && dir != ""; dir = path.Dir(dir) {
			ancestors[dir] = struct{}{}
		}
	}
	return ancestors
}

func groupChangedLabels(g *moduleGroup, changedSet map[string]struct{}) map[string]bool {
	inDiff := make(map[string]bool)
	for _, pkg := range g.pkgs {
		for _, f := range pkg.files {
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
