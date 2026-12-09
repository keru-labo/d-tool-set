package main

import "strings"

const maxCycles = 50

var mermaidTypeReplacer = strings.NewReplacer(
	"\"", "",
	"\n", " ",
	"\r", "",
	"\t", "",
	"{", "",
	"}", "",
)

type RepoReport struct {
	Packages []PackageReport `json:"packages"`
}

type PackageReport struct {
	Dir          string     `json:"dir"`
	DepGraph     string     `json:"depGraph"`
	ClassDiagram string     `json:"classDiagram"`
	Cycles       [][]string `json:"cycles"`
}

type depFile struct {
	label  string
	inDiff bool
}

type depEdge struct {
	from    string
	to      string
	symbols []string
}

type structInfo struct {
	className string
	fields    []structField
	methods   []structMethod
}

type structField struct {
	exported bool
	typeStr  string
	name     string
}

type structMethod struct {
	exported bool
	name     string
	params   string
	returns  string
}

type structRel struct {
	from string
	to   string
}

type structDep struct {
	from   string
	to     string
	labels []string
}

type structKey struct {
	pkgDir string
	name   string
}
