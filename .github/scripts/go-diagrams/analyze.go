package main

import (
	"bufio"
	"cmp"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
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
	SkippedFiles []string   `json:"skippedFiles,omitempty"`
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
	key       structKey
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

type structKeyRel struct {
	from structKey
	to   structKey
}

type moduleGroup struct {
	relDir          string
	pkgs            []*analyzedPkg
	pkgByImportPath map[string]*analyzedPkg
	structClassName map[structKey]string
	skippedFiles    []string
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
	typeParams *ast.FieldList
	structType *ast.StructType
}

type parsedMethod struct {
	file *analyzedFile
	decl *ast.FuncDecl
}

func GenerateReport(root string) (RepoReport, error) {
	return collectRepoReport(root, nil, func(g *moduleGroup) (PackageReport, bool) {
		return buildPackageReport(g, prepareGroup(g), nil, nil), true
	})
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

func collectRepoReport(
	root string,
	allowedDotDirs map[string]struct{},
	build func(*moduleGroup) (PackageReport, bool),
) (RepoReport, error) {
	cleanRoot, err := validateRoot(root)
	if err != nil {
		return RepoReport{}, err
	}

	groups, err := discoverGroups(cleanRoot, allowedDotDirs)
	if err != nil {
		return RepoReport{}, err
	}

	report := RepoReport{Packages: make([]PackageReport, 0, len(groups))}
	for _, g := range groups {
		if pkgReport, include := build(g); include {
			report.Packages = append(report.Packages, pkgReport)
		}
	}
	return report, nil
}

func relSlash(base, target string) (string, error) {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(rel), nil
}

func joinRel(dir, name string) string {
	if dir == "." || dir == "" {
		return name
	}
	return dir + "/" + name
}

func discoverGroups(root string, allowedDotDirs map[string]struct{}) ([]*moduleGroup, error) {
	modPaths := make(map[string]string)
	goFilesByDir := make(map[string][]string)

	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if p == root {
				return nil
			}
			if isAlwaysIgnoredDir(name) {
				return filepath.SkipDir
			}
			if strings.HasPrefix(name, ".") {
				if allowedDotDirs == nil {
					return filepath.SkipDir
				}
				rel, relErr := relSlash(root, p)
				if relErr != nil {
					return relErr
				}
				if _, allowed := allowedDotDirs[rel]; !allowed {
					return filepath.SkipDir
				}
			}
			return nil
		}
		dir := filepath.Dir(p)
		if name == "go.mod" {
			modPath, parseErr := parseGoModPath(p)
			if parseErr != nil {
				return parseErr
			}
			if modPath != "" {
				modPaths[dir] = modPath
			}
			return nil
		}
		if strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
			goFilesByDir[dir] = append(goFilesByDir[dir], p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	groupMap := make(map[string]*moduleGroup)
	for dir, files := range goFilesByDir {
		slices.Sort(files)
		groupRoot, modPath := findEnclosingModule(dir, root, modPaths)
		g, ok := groupMap[groupRoot]
		if !ok {
			rel, err := relSlash(root, groupRoot)
			if err != nil {
				return nil, err
			}
			g = &moduleGroup{
				relDir:          rel,
				pkgByImportPath: make(map[string]*analyzedPkg),
				structClassName: make(map[structKey]string),
			}
			groupMap[groupRoot] = g
		}
		pkgRel, err := relSlash(groupRoot, dir)
		if err != nil {
			return nil, err
		}
		dirRelRoot, err := relSlash(root, dir)
		if err != nil {
			return nil, err
		}
		pkg := &analyzedPkg{
			dir:             dir,
			relDir:          pkgRel,
			files:           make([]*analyzedFile, 0, len(files)),
			topLevelSymbols: make(map[string]string),
			methodsByRecv:   make(map[string][]*parsedMethod),
		}
		for _, f := range files {
			pkg.files = append(pkg.files, &analyzedFile{
				path:            f,
				repoPath:        joinRel(dirRelRoot, filepath.Base(f)),
				allImportNames:  make(map[string]struct{}),
				internalImports: make(map[string]*internalImportRef),
			})
		}
		g.pkgs = append(g.pkgs, pkg)
		if modPath != "" {
			importPath := modPath
			if pkgRel != "." {
				importPath = modPath + "/" + pkgRel
			}
			g.pkgByImportPath[importPath] = pkg
		}
	}

	groups := make([]*moduleGroup, 0, len(groupMap))
	for _, g := range groupMap {
		slices.SortFunc(g.pkgs, func(a, b *analyzedPkg) int {
			return cmp.Compare(a.dir, b.dir)
		})
		multiPkg := len(g.pkgs) > 1
		for _, pkg := range g.pkgs {
			for _, f := range pkg.files {
				base := filepath.Base(f.path)
				if multiPkg {
					f.label = joinRel(pkg.relDir, base)
				} else {
					f.label = base
				}
			}
		}
		groups = append(groups, g)
	}
	slices.SortFunc(groups, func(a, b *moduleGroup) int {
		return cmp.Compare(a.relDir, b.relDir)
	})
	return groups, nil
}

func isAlwaysIgnoredDir(name string) bool {
	return name == ".git" || name == "vendor" || name == "testdata" || name == "node_modules"
}

func parseGoModPath(goModFile string) (string, error) {
	f, err := os.Open(goModFile)
	if err != nil {
		return "", err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line, _, _ := strings.Cut(scanner.Text(), "//")
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module")
		if !ok || len(rest) == 0 || (rest[0] != ' ' && rest[0] != '\t') {
			continue
		}
		mod := strings.TrimSpace(rest)
		if len(mod) >= 2 && (mod[0] == '"' || mod[0] == '`') {
			if unquoted, err := strconv.Unquote(mod); err == nil {
				mod = unquoted
			}
		}
		return mod, nil
	}
	return "", scanner.Err()
}

func findEnclosingModule(dir, root string, modPaths map[string]string) (string, string) {
	for curr := dir; ; {
		if modPath, ok := modPaths[curr]; ok {
			return curr, modPath
		}
		parent := filepath.Dir(curr)
		if curr == root || parent == curr {
			return dir, ""
		}
		curr = parent
	}
}

func prepareGroup(g *moduleGroup) []depEdge {
	parseGroupPass1(g)
	resolveGroupImports(g)
	assignStructClassNames(g)
	return analyzeDependenciesPass2(g)
}

func buildPackageReport(g *moduleGroup, edges []depEdge, scope, inDiff map[string]bool) PackageReport {
	var files []depFile
	for _, pkg := range g.pkgs {
		for _, f := range pkg.files {
			if scope == nil || scope[f.label] {
				files = append(files, depFile{label: f.label, inDiff: inDiff[f.label]})
			}
		}
	}
	slices.SortFunc(files, func(a, b depFile) int {
		return cmp.Compare(a.label, b.label)
	})

	labels := make([]string, len(files))
	for i, f := range files {
		labels[i] = f.label
	}
	structs, compositions, dependencies := analyzeStructs(g, inDiff)

	return PackageReport{
		Dir:          g.relDir,
		DepGraph:     renderDepGraph(files, edges, scope != nil),
		ClassDiagram: renderClassDiagram(structs, compositions, dependencies),
		Cycles:       detectCycles(labels, edges),
		SkippedFiles: g.skippedFiles,
	}
}

func parseGroupPass1(g *moduleGroup) {
	fset := token.NewFileSet()
	for _, pkg := range g.pkgs {
		parsed := pkg.files[:0]
		for _, f := range pkg.files {
			astFile, err := parser.ParseFile(fset, f.path, nil, 0)
			if err != nil {
				g.skippedFiles = append(g.skippedFiles, f.repoPath)
				continue
			}
			parsed = append(parsed, f)
			f.astFile = astFile
			if pkg.pkgName == "" && astFile.Name != nil {
				pkg.pkgName = astFile.Name.Name
			}

			recordSymbol := func(name string) {
				if name == "" || name == "_" {
					return
				}
				if _, exists := pkg.topLevelSymbols[name]; !exists {
					pkg.topLevelSymbols[name] = f.label
				}
			}

			for _, decl := range astFile.Decls {
				switch d := decl.(type) {
				case *ast.GenDecl:
					for _, spec := range d.Specs {
						switch s := spec.(type) {
						case *ast.TypeSpec:
							if s.Name == nil || s.Name.Name == "_" {
								continue
							}
							recordSymbol(s.Name.Name)
							if st, ok := s.Type.(*ast.StructType); ok {
								pkg.structs = append(pkg.structs, &parsedStruct{
									file:       f,
									name:       s.Name.Name,
									typeParams: s.TypeParams,
									structType: st,
								})
							}
						case *ast.ValueSpec:
							for _, name := range s.Names {
								if name != nil {
									recordSymbol(name.Name)
								}
							}
						}
					}
				case *ast.FuncDecl:
					if d.Recv == nil {
						if d.Name != nil && d.Name.Name != "init" {
							recordSymbol(d.Name.Name)
						}
					} else if len(d.Recv.List) > 0 {
						recvName := extractBaseTypeName(d.Recv.List[0].Type)
						if recvName != "" && d.Name != nil && d.Name.Name != "_" {
							pkg.methodsByRecv[recvName] = append(pkg.methodsByRecv[recvName], &parsedMethod{
								file: f,
								decl: d,
							})
						}
					}
				}
			}
		}
		pkg.files = parsed
	}
	slices.Sort(g.skippedFiles)
}

func resolveGroupImports(g *moduleGroup) {
	for _, pkg := range g.pkgs {
		for _, f := range pkg.files {
			for _, imp := range f.astFile.Imports {
				impPath, err := strconv.Unquote(imp.Path.Value)
				if err != nil {
					continue
				}
				targetPkg := g.pkgByImportPath[impPath]
				isOtherInternal := targetPkg != nil && targetPkg != pkg
				var explicit string
				if imp.Name != nil {
					explicit = imp.Name.Name
				}

				switch explicit {
				case "_":
					if isOtherInternal {
						f.blankImports = append(f.blankImports, targetPkg)
					}
				case ".":
					if isOtherInternal {
						f.dotImports = append(f.dotImports, &internalImportRef{pkg: targetPkg})
					}
				default:
					alias := explicit
					if alias == "" {
						if targetPkg != nil && targetPkg.pkgName != "" {
							alias = targetPkg.pkgName
						} else {
							alias = defaultImportAlias(impPath)
						}
					}
					if alias != "" {
						f.allImportNames[alias] = struct{}{}
						if isOtherInternal {
							f.internalImports[alias] = &internalImportRef{pkg: targetPkg}
						}
					}
				}
			}
		}
	}
}

func defaultImportAlias(impPath string) string {
	base := path.Base(impPath)
	if isVersionSegment(base) {
		if parent := path.Base(path.Dir(impPath)); parent != "." && parent != "/" && parent != "" {
			return parent
		}
	}
	return base
}

func isVersionSegment(seg string) bool {
	if len(seg) < 2 || seg[0] != 'v' {
		return false
	}
	for i := 1; i < len(seg); i++ {
		if seg[i] < '0' || seg[i] > '9' {
			return false
		}
	}
	return true
}

func assignStructClassNames(g *moduleGroup) {
	multiPkg := len(g.pkgs) > 1
	pkgNameCounts := make(map[string]int, len(g.pkgs))
	for _, pkg := range g.pkgs {
		pkgNameCounts[pkg.pkgName]++
	}
	used := make(map[string]bool)
	for _, pkg := range g.pkgs {
		prefix := ""
		if multiPkg {
			name := pkg.pkgName
			if (pkgNameCounts[name] > 1 || name == "") && pkg.relDir != "." && pkg.relDir != "" {
				name = pkg.relDir
			}
			prefix = sanitizeClassIdent(name) + "_"
		}
		for _, st := range pkg.structs {
			base := prefix + sanitizeClassIdent(st.name)
			className := base
			for n := 2; used[className]; n++ {
				className = fmt.Sprintf("%s_%d", base, n)
			}
			used[className] = true
			g.structClassName[structKey{pkgDir: pkg.dir, name: st.name}] = className
		}
	}
}

func sanitizeClassIdent(s string) string {
	if s == "" {
		return "Type"
	}
	return strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			return r
		}
		return '_'
	}, s)
}

type scopeStack struct {
	frames []map[string]struct{}
}

func (s *scopeStack) push() { s.frames = append(s.frames, nil) }
func (s *scopeStack) pop()  { s.frames = s.frames[:len(s.frames)-1] }

func (s *scopeStack) declare(name string) {
	if name == "" || name == "_" || len(s.frames) == 0 {
		return
	}
	top := len(s.frames) - 1
	if s.frames[top] == nil {
		s.frames[top] = make(map[string]struct{})
	}
	s.frames[top][name] = struct{}{}
}

func (s *scopeStack) declareFields(fields *ast.FieldList) {
	if fields == nil {
		return
	}
	for _, f := range fields.List {
		for _, name := range f.Names {
			if name != nil {
				s.declare(name.Name)
			}
		}
	}
}

func (s *scopeStack) isShadowed(name string) bool {
	for i := len(s.frames) - 1; i >= 0; i-- {
		if _, ok := s.frames[i][name]; ok {
			return true
		}
	}
	return false
}

type edgeKey struct {
	from string
	to   string
}

type refWalker struct {
	pkg      *analyzedPkg
	file     *analyzedFile
	scopes   scopeStack
	edgeSyms map[edgeKey]map[string]struct{}
}

func addToSetMap[K comparable](m map[K]map[string]struct{}, k K, v string) {
	set, ok := m[k]
	if !ok {
		set = make(map[string]struct{})
		m[k] = set
	}
	set[v] = struct{}{}
}

func sortedKeys(set map[string]struct{}) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func analyzeDependenciesPass2(g *moduleGroup) []depEdge {
	edgeSyms := make(map[edgeKey]map[string]struct{})

	for _, pkg := range g.pkgs {
		for _, f := range pkg.files {
			w := &refWalker{pkg: pkg, file: f, edgeSyms: edgeSyms}
			walkNodes(w, f.astFile.Decls)

			addFallbackImport := func(targetPkg *analyzedPkg) {
				if len(targetPkg.files) == 0 {
					return
				}
				relPkg := targetPkg.relDir
				if relPkg == "." || relPkg == "" {
					relPkg = targetPkg.pkgName
				}
				w.addEdge(targetPkg.files[0].label, "import "+relPkg)
			}

			for _, ref := range f.internalImports {
				if !ref.matched {
					addFallbackImport(ref.pkg)
				}
			}
			for _, ref := range f.dotImports {
				if !ref.matched {
					addFallbackImport(ref.pkg)
				}
			}
			for _, targetPkg := range f.blankImports {
				addFallbackImport(targetPkg)
			}
		}
	}

	edges := make([]depEdge, 0, len(edgeSyms))
	for k, symSet := range edgeSyms {
		edges = append(edges, depEdge{from: k.from, to: k.to, symbols: sortedKeys(symSet)})
	}
	slices.SortFunc(edges, func(a, b depEdge) int {
		return cmp.Or(cmp.Compare(a.from, b.from), cmp.Compare(a.to, b.to))
	})
	return edges
}

func (w *refWalker) addEdge(targetFile, symbol string) {
	if targetFile == "" || targetFile == w.file.label {
		return
	}
	addToSetMap(w.edgeSyms, edgeKey{from: w.file.label, to: targetFile}, symbol)
}

func (w *refWalker) scoped(fn func()) {
	w.scopes.push()
	fn()
	w.scopes.pop()
}

func (w *refWalker) walk(nodes ...ast.Node) {
	for _, n := range nodes {
		if n != nil {
			ast.Walk(w, n)
		}
	}
}

func walkNodes[T ast.Node](w *refWalker, nodes []T) {
	for _, n := range nodes {
		w.walk(n)
	}
}

func (w *refWalker) walkFieldTypes(fields *ast.FieldList) {
	if fields == nil {
		return
	}
	for _, f := range fields.List {
		w.walk(f.Type)
	}
}

func (w *refWalker) walkFunc(ft *ast.FuncType, body *ast.BlockStmt) {
	if ft != nil {
		w.scopes.declareFields(ft.TypeParams)
		w.walkFieldTypes(ft.TypeParams)
		w.walkFieldTypes(ft.Params)
		w.walkFieldTypes(ft.Results)
		w.scopes.declareFields(ft.Params)
		w.scopes.declareFields(ft.Results)
	}
	if body != nil {
		walkNodes(w, body.List)
	}
}

func (w *refWalker) walkAssignLHS(define bool, lhs ...ast.Expr) {
	for _, expr := range lhs {
		if define {
			if id, ok := expr.(*ast.Ident); ok {
				w.scopes.declare(id.Name)
				continue
			}
		}
		w.walk(expr)
	}
}

func visitReceiverTypeParams(expr ast.Expr, fn func(string)) ast.Expr {
	for {
		switch e := expr.(type) {
		case *ast.StarExpr:
			expr = e.X
		case *ast.ParenExpr:
			expr = e.X
		case *ast.IndexExpr:
			if id, ok := e.Index.(*ast.Ident); ok && id.Name != "" && id.Name != "_" {
				fn(id.Name)
			}
			expr = e.X
		case *ast.IndexListExpr:
			for _, idx := range e.Indices {
				if id, ok := idx.(*ast.Ident); ok && id.Name != "" && id.Name != "_" {
					fn(id.Name)
				}
			}
			expr = e.X
		default:
			return expr
		}
	}
}

func (w *refWalker) Visit(node ast.Node) ast.Visitor {
	if node == nil {
		return nil
	}
	switch n := node.(type) {
	case *ast.GenDecl:
		for _, spec := range n.Specs {
			switch s := spec.(type) {
			case *ast.TypeSpec:
				if s.Name != nil {
					w.scopes.declare(s.Name.Name)
				}
				w.scoped(func() {
					w.scopes.declareFields(s.TypeParams)
					w.walkFieldTypes(s.TypeParams)
					w.walk(s.Type)
				})
			case *ast.ValueSpec:
				w.walk(s.Type)
				walkNodes(w, s.Values)
				for _, name := range s.Names {
					if name != nil {
						w.scopes.declare(name.Name)
					}
				}
			}
		}
		return nil
	case *ast.FuncDecl:
		w.scoped(func() {
			if n.Recv != nil {
				for _, f := range n.Recv.List {
					w.walk(visitReceiverTypeParams(f.Type, w.scopes.declare))
				}
				w.scopes.declareFields(n.Recv)
			}
			w.walkFunc(n.Type, n.Body)
		})
		return nil
	case *ast.FuncLit:
		w.scoped(func() { w.walkFunc(n.Type, n.Body) })
		return nil
	case *ast.FuncType:
		if n != nil {
			w.scoped(func() {
				w.scopes.declareFields(n.TypeParams)
				w.walkFieldTypes(n.TypeParams)
				w.walkFieldTypes(n.Params)
				w.walkFieldTypes(n.Results)
			})
		}
		return nil
	case *ast.LabeledStmt:
		w.walk(n.Stmt)
		return nil
	case *ast.BranchStmt:
		return nil
	case *ast.AssignStmt:
		walkNodes(w, n.Rhs)
		w.walkAssignLHS(n.Tok == token.DEFINE, n.Lhs...)
		return nil
	case *ast.BlockStmt:
		if n != nil {
			w.scoped(func() { walkNodes(w, n.List) })
		}
		return nil
	case *ast.IfStmt:
		w.scoped(func() { w.walk(n.Init, n.Cond, n.Body, n.Else) })
		return nil
	case *ast.SwitchStmt:
		w.scoped(func() { w.walk(n.Init, n.Tag, n.Body) })
		return nil
	case *ast.TypeSwitchStmt:
		w.scoped(func() { w.walk(n.Init, n.Assign, n.Body) })
		return nil
	case *ast.ForStmt:
		w.scoped(func() { w.walk(n.Init, n.Cond, n.Post, n.Body) })
		return nil
	case *ast.RangeStmt:
		w.scoped(func() {
			w.walk(n.X)
			w.walkAssignLHS(n.Tok == token.DEFINE, n.Key, n.Value)
			w.walk(n.Body)
		})
		return nil
	case *ast.CaseClause:
		w.scoped(func() { walkNodes(w, n.List); walkNodes(w, n.Body) })
		return nil
	case *ast.CommClause:
		w.scoped(func() { w.walk(n.Comm); walkNodes(w, n.Body) })
		return nil
	case *ast.Ident:
		w.handleIdent(n.Name)
		return nil
	case *ast.SelectorExpr:
		if id, ok := n.X.(*ast.Ident); ok && !w.scopes.isShadowed(id.Name) {
			if ref, isInternal := w.file.internalImports[id.Name]; isInternal {
				if targetFile, exists := ref.pkg.topLevelSymbols[n.Sel.Name]; exists {
					ref.matched = true
					w.addEdge(targetFile, id.Name+"."+n.Sel.Name)
				}
				return nil
			}
			if _, isImport := w.file.allImportNames[id.Name]; isImport {
				return nil
			}
		}
		w.walk(n.X)
		return nil
	case *ast.KeyValueExpr:
		if _, isIdent := n.Key.(*ast.Ident); !isIdent {
			w.walk(n.Key)
		}
		w.walk(n.Value)
		return nil
	case *ast.StructType:
		w.walkFieldTypes(n.Fields)
		return nil
	case *ast.InterfaceType:
		w.walkFieldTypes(n.Methods)
		return nil
	default:
		return w
	}
}

func (w *refWalker) handleIdent(name string) {
	if name == "" || name == "_" || w.scopes.isShadowed(name) {
		return
	}
	if _, isImport := w.file.allImportNames[name]; isImport {
		return
	}
	if targetFile, ok := w.pkg.topLevelSymbols[name]; ok {
		w.addEdge(targetFile, name)
		return
	}
	if ast.IsExported(name) {
		for _, ref := range w.file.dotImports {
			if targetFile, ok := ref.pkg.topLevelSymbols[name]; ok {
				ref.matched = true
				w.addEdge(targetFile, name)
			}
		}
	}
}

func detectCycles(nodes []string, edges []depEdge) [][]string {
	n := len(nodes)
	if n < 2 || len(edges) == 0 {
		return [][]string{}
	}

	idxByNode := make(map[string]int, n)
	for i, name := range nodes {
		idxByNode[name] = i
	}

	adj := make([][]int, n)
	for _, e := range edges {
		u, okU := idxByNode[e.from]
		v, okV := idxByNode[e.to]
		if !okU || !okV || u == v {
			continue
		}
		adj[u] = append(adj[u], v)
	}
	for u := range adj {
		slices.Sort(adj[u])
		adj[u] = slices.Compact(adj[u])
	}

	sccs := tarjanSCC(n, adj)
	cycles := make([][]string, 0)
	sccMark := make([]int, n)
	blocked := make([]bool, n)
	blockMap := make([][]int, n)
	var stack []int

	var unblock func(u int)
	unblock = func(u int) {
		blocked[u] = false
		for len(blockMap[u]) > 0 {
			w := blockMap[u][len(blockMap[u])-1]
			blockMap[u] = blockMap[u][:len(blockMap[u])-1]
			if blocked[w] {
				unblock(w)
			}
		}
	}

	for sccIdx, scc := range sccs {
		if len(scc) < 2 || len(cycles) >= maxCycles {
			continue
		}
		slices.Sort(scc)
		mark := sccIdx + 1
		for _, v := range scc {
			sccMark[v] = mark
		}

		for _, start := range scc {
			if len(cycles) >= maxCycles {
				break
			}
			for _, v := range scc {
				blocked[v] = false
				blockMap[v] = blockMap[v][:0]
			}
			stack = stack[:0]

			var circuit func(v int) bool
			circuit = func(v int) bool {
				if len(cycles) >= maxCycles {
					return false
				}
				found := false
				stack = append(stack, v)
				blocked[v] = true

				for _, w := range adj[v] {
					if sccMark[w] != mark || w < start {
						continue
					}
					if w == start {
						cycle := make([]string, len(stack))
						for i, idx := range stack {
							cycle[i] = nodes[idx]
						}
						cycles = append(cycles, cycle)
						found = true
					} else if !blocked[w] && circuit(w) {
						found = true
					}
					if len(cycles) >= maxCycles {
						break
					}
				}

				if found {
					unblock(v)
				} else {
					for _, w := range adj[v] {
						if sccMark[w] == mark && w >= start {
							blockMap[w] = append(blockMap[w], v)
						}
					}
				}
				stack = stack[:len(stack)-1]
				return found
			}

			circuit(start)
		}
	}

	slices.SortFunc(cycles, slices.Compare)
	return cycles
}

func tarjanSCC(n int, adj [][]int) [][]int {
	index := 0
	indices := make([]int, n)
	lowlink := make([]int, n)
	onStack := make([]bool, n)
	for i := range indices {
		indices[i] = -1
	}
	var stack []int
	var sccs [][]int

	var strongConnect func(v int)
	strongConnect = func(v int) {
		indices[v] = index
		lowlink[v] = index
		index++
		stack = append(stack, v)
		onStack[v] = true

		for _, w := range adj[v] {
			if indices[w] == -1 {
				strongConnect(w)
				lowlink[v] = min(lowlink[v], lowlink[w])
			} else if onStack[w] {
				lowlink[v] = min(lowlink[v], indices[w])
			}
		}

		if lowlink[v] == indices[v] {
			var comp []int
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[w] = false
				comp = append(comp, w)
				if w == v {
					break
				}
			}
			sccs = append(sccs, comp)
		}
	}

	for v := range n {
		if indices[v] == -1 {
			strongConnect(v)
		}
	}
	return sccs
}

func collectTypeParamNames(fields *ast.FieldList, dst map[string]bool) map[string]bool {
	if fields == nil {
		return dst
	}
	for _, f := range fields.List {
		for _, name := range f.Names {
			if name != nil && name.Name != "" && name.Name != "_" {
				if dst == nil {
					dst = make(map[string]bool)
				}
				dst[name.Name] = true
			}
		}
	}
	return dst
}

func analyzeStructs(g *moduleGroup, inDiff map[string]bool) ([]structInfo, []structRel, []structDep) {
	var seeds map[structKey]bool
	if inDiff != nil {
		seeds = make(map[structKey]bool)
		for _, pkg := range g.pkgs {
			for _, ps := range pkg.structs {
				if inDiff[ps.file.label] {
					seeds[structKey{pkgDir: pkg.dir, name: ps.name}] = true
				}
			}
		}
		if len(seeds) == 0 {
			return nil, nil, nil
		}
	}

	var structs []structInfo
	compSet := make(map[structKeyRel]struct{})
	depMap := make(map[structKeyRel]map[string]struct{})

	addDep := func(from, to structKey, label string) {
		if from != to {
			addToSetMap(depMap, structKeyRel{from: from, to: to}, label)
		}
	}

	for _, pkg := range g.pkgs {
		for _, ps := range pkg.structs {
			key := structKey{pkgDir: pkg.dir, name: ps.name}
			info := structInfo{key: key, className: g.structClassName[key]}
			addComp := func(target structKey) {
				compSet[structKeyRel{from: key, to: target}] = struct{}{}
			}
			structTypeParams := collectTypeParamNames(ps.typeParams, nil)

			if ps.structType.Fields != nil {
				for _, field := range ps.structType.Fields.List {
					typeStr := formatType(field.Type)
					if len(field.Names) == 0 {
						embName := extractEmbeddedName(field.Type)
						info.fields = append(info.fields, structField{
							exported: ast.IsExported(embName),
							typeStr:  typeStr,
							name:     embName,
						})
						collectStructRefs(field.Type, pkg, ps.file, g, structTypeParams, addComp, func(target structKey) {
							addDep(key, target, embName)
						})
						continue
					}
					for _, name := range field.Names {
						info.fields = append(info.fields, structField{
							exported: ast.IsExported(name.Name),
							typeStr:  typeStr,
							name:     name.Name,
						})
					}
					fieldNames := field.Names
					collectStructRefs(field.Type, pkg, ps.file, g, structTypeParams, addComp, func(target structKey) {
						for _, name := range fieldNames {
							addDep(key, target, name.Name)
						}
					})
				}
			}

			for _, pm := range pkg.methodsByRecv[ps.name] {
				methodName := pm.decl.Name.Name
				info.methods = append(info.methods, structMethod{
					exported: ast.IsExported(methodName),
					name:     methodName,
					params:   formatParams(pm.decl.Type.Params),
					returns:  formatReturns(pm.decl.Type.Results),
				})
				var methodTypeParams map[string]bool
				if pm.decl.Recv != nil && len(pm.decl.Recv.List) > 0 {
					visitReceiverTypeParams(pm.decl.Recv.List[0].Type, func(name string) {
						if methodTypeParams == nil {
							methodTypeParams = make(map[string]bool)
						}
						methodTypeParams[name] = true
					})
				}
				collectStructRefs(pm.decl.Type, pkg, pm.file, g, methodTypeParams, nil, func(target structKey) {
					addDep(key, target, methodName)
				})
			}

			slices.SortFunc(info.methods, func(a, b structMethod) int {
				return cmp.Compare(a.name, b.name)
			})
			structs = append(structs, info)
		}
	}

	var visible map[structKey]bool
	if inDiff != nil {
		visible = maps.Clone(seeds)
		for rel := range compSet {
			if seeds[rel.from] {
				visible[rel.to] = true
			}
		}
		for rel := range depMap {
			if seeds[rel.from] {
				visible[rel.to] = true
			}
		}
		structs = slices.DeleteFunc(structs, func(st structInfo) bool {
			return !visible[st.key]
		})
	}

	slices.SortFunc(structs, func(a, b structInfo) int {
		return cmp.Compare(a.className, b.className)
	})

	compositions := make([]structRel, 0, len(compSet))
	for rel := range compSet {
		if visible == nil || (visible[rel.from] && visible[rel.to]) {
			compositions = append(compositions, structRel{
				from: g.structClassName[rel.from],
				to:   g.structClassName[rel.to],
			})
		}
	}
	slices.SortFunc(compositions, func(a, b structRel) int {
		return cmp.Or(cmp.Compare(a.from, b.from), cmp.Compare(a.to, b.to))
	})

	dependencies := make([]structDep, 0, len(depMap))
	for rel, labelSet := range depMap {
		if visible == nil || (visible[rel.from] && visible[rel.to]) {
			dependencies = append(dependencies, structDep{
				from:   g.structClassName[rel.from],
				to:     g.structClassName[rel.to],
				labels: sortedKeys(labelSet),
			})
		}
	}
	slices.SortFunc(dependencies, func(a, b structDep) int {
		return cmp.Or(cmp.Compare(a.from, b.from), cmp.Compare(a.to, b.to))
	})

	return structs, compositions, dependencies
}

func collectStructRefs(expr ast.Expr, pkg *analyzedPkg, file *analyzedFile, g *moduleGroup, typeParams map[string]bool, onDirect, onFunc func(structKey)) {
	if expr == nil {
		return
	}
	ast.Inspect(expr, func(n ast.Node) bool {
		switch e := n.(type) {
		case *ast.Ident:
			if onDirect == nil || typeParams[e.Name] {
				return false
			}
			key := structKey{pkgDir: pkg.dir, name: e.Name}
			if _, ok := g.structClassName[key]; ok {
				onDirect(key)
				return false
			}
			if ast.IsExported(e.Name) {
				for _, ref := range file.dotImports {
					dotKey := structKey{pkgDir: ref.pkg.dir, name: e.Name}
					if _, ok := g.structClassName[dotKey]; ok {
						onDirect(dotKey)
					}
				}
			}
			return false
		case *ast.SelectorExpr:
			if onDirect != nil {
				if id, ok := e.X.(*ast.Ident); ok && !typeParams[id.Name] {
					if ref, isInternal := file.internalImports[id.Name]; isInternal {
						selKey := structKey{pkgDir: ref.pkg.dir, name: e.Sel.Name}
						if _, ok := g.structClassName[selKey]; ok {
							onDirect(selKey)
						}
					}
				}
			}
			return false
		case *ast.ArrayType:
			collectStructRefs(e.Elt, pkg, file, g, typeParams, onDirect, onFunc)
			return false
		case *ast.Field:
			collectStructRefs(e.Type, pkg, file, g, typeParams, onDirect, onFunc)
			return false
		case *ast.FuncType:
			if onFunc == nil {
				return false
			}
			fnTypeParams := typeParams
			if e.TypeParams != nil {
				fnTypeParams = collectTypeParamNames(e.TypeParams, maps.Clone(typeParams))
			}
			for _, list := range []*ast.FieldList{e.Params, e.Results} {
				if list != nil {
					for _, f := range list.List {
						collectStructRefs(f.Type, pkg, file, g, fnTypeParams, onFunc, onFunc)
					}
				}
			}
			return false
		default:
			return true
		}
	})
}

func unwrapTypeExpr(expr ast.Expr) ast.Expr {
	for {
		switch e := expr.(type) {
		case *ast.StarExpr:
			expr = e.X
		case *ast.ParenExpr:
			expr = e.X
		case *ast.IndexExpr:
			expr = e.X
		case *ast.IndexListExpr:
			expr = e.X
		default:
			return expr
		}
	}
}

func extractBaseTypeName(expr ast.Expr) string {
	if id, ok := unwrapTypeExpr(expr).(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

func extractEmbeddedName(expr ast.Expr) string {
	switch e := unwrapTypeExpr(expr).(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return e.Sel.Name
	default:
		return formatType(e)
	}
}

func formatType(expr ast.Expr) string {
	return sanitizeMermaidType(formatTypeExpr(expr, false))
}

func wrapGeneric(inGeneric bool, base, args string) string {
	if inGeneric {
		return base + "[" + args + "]"
	}
	return base + "~" + args + "~"
}

func formatTypeExpr(expr ast.Expr, inGeneric bool) string {
	if expr == nil {
		return ""
	}
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return formatTypeExpr(e.X, inGeneric) + "." + e.Sel.Name
	case *ast.StarExpr:
		return "*" + formatTypeExpr(e.X, inGeneric)
	case *ast.ArrayType:
		elt := formatTypeExpr(e.Elt, inGeneric)
		if e.Len == nil {
			return elt + "[]"
		}
		return elt + "[" + formatArrayLen(e.Len) + "]"
	case *ast.MapType:
		key, val := formatTypeExpr(e.Key, true), formatTypeExpr(e.Value, true)
		if inGeneric {
			return "map[" + key + "]" + val
		}
		return "map~" + key + ", " + val + "~"
	case *ast.ChanType:
		val := formatTypeExpr(e.Value, true)
		if inGeneric {
			return "chan " + val
		}
		return "chan~" + val + "~"
	case *ast.FuncType:
		return "func"
	case *ast.StructType:
		return "struct"
	case *ast.InterfaceType:
		if e.Methods == nil || len(e.Methods.List) == 0 {
			return "any"
		}
		return "interface"
	case *ast.Ellipsis:
		return "..." + formatTypeExpr(e.Elt, inGeneric)
	case *ast.IndexExpr:
		return wrapGeneric(inGeneric, formatTypeExpr(e.X, inGeneric), formatTypeExpr(e.Index, true))
	case *ast.IndexListExpr:
		parts := make([]string, len(e.Indices))
		for i, idx := range e.Indices {
			parts[i] = formatTypeExpr(idx, true)
		}
		return wrapGeneric(inGeneric, formatTypeExpr(e.X, inGeneric), strings.Join(parts, ", "))
	case *ast.ParenExpr:
		return formatTypeExpr(e.X, inGeneric)
	case *ast.UnaryExpr:
		return e.Op.String() + formatTypeExpr(e.X, inGeneric)
	case *ast.BinaryExpr:
		return formatTypeExpr(e.X, inGeneric) + " | " + formatTypeExpr(e.Y, inGeneric)
	default:
		return "any"
	}
}

func formatArrayLen(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.BasicLit:
		return e.Value
	case *ast.Ellipsis:
		return "..."
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return formatTypeExpr(e.X, true) + "." + e.Sel.Name
	case *ast.BinaryExpr:
		return formatArrayLen(e.X) + e.Op.String() + formatArrayLen(e.Y)
	default:
		return "N"
	}
}

func formatParams(fields *ast.FieldList) string {
	if fields == nil || len(fields.List) == 0 {
		return ""
	}
	var parts []string
	for _, f := range fields.List {
		t := formatType(f.Type)
		if len(f.Names) == 0 {
			parts = append(parts, t)
			continue
		}
		for _, name := range f.Names {
			parts = append(parts, sanitizeMermaidType(name.Name)+" "+t)
		}
	}
	return strings.Join(parts, ", ")
}

func formatReturns(fields *ast.FieldList) string {
	if fields == nil || len(fields.List) == 0 {
		return ""
	}
	var parts []string
	for _, f := range fields.List {
		t := formatType(f.Type)
		for range max(1, len(f.Names)) {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, ", ")
}

func sanitizeMermaidType(s string) string {
	return strings.TrimSpace(mermaidTypeReplacer.Replace(s))
}
