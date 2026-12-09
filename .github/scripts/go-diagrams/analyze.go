package main

import (
	"fmt"
	"go/ast"
	"os"
	"path/filepath"
	"strings"
)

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

type moduleGroup struct {
	relDir          string
	pkgs            []*analyzedPkg
	pkgByImportPath map[string]*analyzedPkg
	structClassName map[structKey]string
}

type analyzedPkg struct {
	dir             string
	relDir          string
	pkgName         string
	files           []*analyzedFile
	topLevelSymbols map[string]string
	structs         []*parsedStruct
	methodsByRecv   map[string][]*parsedMethod
}

type analyzedFile struct {
	path            string
	repoPath        string
	label           string
	astFile         *ast.File
	allImportNames  map[string]struct{}
	internalImports map[string]*internalImportRef
	dotImports      []*internalImportRef
	blankImports    []*analyzedPkg
}

type internalImportRef struct {
	pkg     *analyzedPkg
	matched bool
}

type parsedStruct struct {
	file       *analyzedFile
	name       string
	structType *ast.StructType
}

type parsedMethod struct {
	file *analyzedFile
	decl *ast.FuncDecl
}

func validateRoot(root string) (string, error) {
	cleanRoot := filepath.Clean(root)
	info, err := os.Stat(cleanRoot)
	if err != nil {
		return "", fmt.Errorf("stat root %q: %w", root, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("root %q is not a directory", root)
	}
	return cleanRoot, nil
}

func isAlwaysIgnoredDir(name string) bool {
	switch name {
	case ".git", "vendor", "testdata", "node_modules":
		return true
	default:
		return false
	}
}

func findEnclosingModule(dir, root string, modPaths map[string]string) (string, string) {
	curr := dir
	for {
		if modPath, ok := modPaths[curr]; ok {
			return curr, modPath
		}
		if curr == root {
			break
		}
		parent := filepath.Dir(curr)
		if parent == curr {
			break
		}
		curr = parent
	}
	return dir, ""
}
