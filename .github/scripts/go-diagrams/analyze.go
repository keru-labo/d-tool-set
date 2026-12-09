package main

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const maxCycles = 50

type RepoReport struct {
	Packages []PackageReport `json:"packages"`
}

type PackageReport struct {
	Dir          string     `json:"dir"`
	DepGraph     string     `json:"depGraph"`
	ClassDiagram string     `json:"classDiagram"`
	Files        []FileNode `json:"files"`
	StructFiles  []FileNode `json:"structFiles"`
	Cycles       [][]string `json:"cycles"`
}

type FileNode struct {
	Label  string `json:"label"`
	Path   string `json:"path"`
	InDiff bool   `json:"inDiff"`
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
	rootDir         string
	relDir          string
	modulePath      string
	pkgDirs         []string
	pkgs            map[string]*analyzedPkg
	pkgByImportPath map[string]*analyzedPkg
	multiPkg        bool
	structClassName map[structKey]string
}

type analyzedPkg struct {
	dir             string
	relDir          string
	pkgName         string
	importPath      string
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
	blankImports    []*internalImportRef
}

type internalImportRef struct {
	alias   string
	pkg     *analyzedPkg
	matched bool
}

type parsedStruct struct {
	pkg        *analyzedPkg
	file       *analyzedFile
	name       string
	structType *ast.StructType
}

type parsedMethod struct {
	pkg      *analyzedPkg
	file     *analyzedFile
	recvName string
	decl     *ast.FuncDecl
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

func GenerateReport(root string) (RepoReport, error) {
	cleanRoot, err := validateRoot(root)
	if err != nil {
		return RepoReport{}, err
	}

	groups, err := discoverGroups(cleanRoot, nil)
	if err != nil {
		return RepoReport{}, err
	}

	report := RepoReport{
		Packages: make([]PackageReport, 0, len(groups)),
	}
	for _, g := range groups {
		allEdges, err := prepareGroup(g)
		if err != nil {
			return RepoReport{}, err
		}
		report.Packages = append(report.Packages, buildPackageReport(g, allEdges, nil, nil))
	}

	sort.Slice(report.Packages, func(i, j int) bool {
		return report.Packages[i].Dir < report.Packages[j].Dir
	})
	return report, nil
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
			if p != root {
				rel, relErr := filepath.Rel(root, p)
				if relErr != nil {
					return relErr
				}
				if shouldSkipDir(name, filepath.ToSlash(rel), allowedDotDirs) {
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
		sort.Strings(files)
		groupRoot, modPath := findEnclosingModule(dir, root, modPaths)
		g, ok := groupMap[groupRoot]
		if !ok {
			rel, err := filepath.Rel(root, groupRoot)
			if err != nil {
				return nil, err
			}
			g = &moduleGroup{
				rootDir:         groupRoot,
				relDir:          filepath.ToSlash(rel),
				modulePath:      modPath,
				pkgs:            make(map[string]*analyzedPkg),
				pkgByImportPath: make(map[string]*analyzedPkg),
				structClassName: make(map[structKey]string),
			}
			groupMap[groupRoot] = g
		}
		g.pkgDirs = append(g.pkgDirs, dir)
		pkgRel, err := filepath.Rel(groupRoot, dir)
		if err != nil {
			return nil, err
		}
		pkgRelSlash := filepath.ToSlash(pkgRel)
		pkg := &analyzedPkg{
			dir:             dir,
			relDir:          pkgRelSlash,
			topLevelSymbols: make(map[string]string),
			methodsByRecv:   make(map[string][]*parsedMethod),
		}
		if modPath != "" {
			if pkgRelSlash == "." {
				pkg.importPath = modPath
			} else {
				pkg.importPath = modPath + "/" + pkgRelSlash
			}
		}
		for _, f := range files {
			relPath, err := filepath.Rel(root, f)
			if err != nil {
				return nil, err
			}
			pkg.files = append(pkg.files, &analyzedFile{
				path:            f,
				repoPath:        filepath.ToSlash(relPath),
				allImportNames:  make(map[string]struct{}),
				internalImports: make(map[string]*internalImportRef),
			})
		}
		g.pkgs[dir] = pkg
		if pkg.importPath != "" {
			g.pkgByImportPath[pkg.importPath] = pkg
		}
	}

	groups := make([]*moduleGroup, 0, len(groupMap))
	for _, g := range groupMap {
		sort.Strings(g.pkgDirs)
		g.multiPkg = len(g.pkgDirs) > 1
		for _, dir := range g.pkgDirs {
			pkg := g.pkgs[dir]
			for _, f := range pkg.files {
				if g.multiPkg {
					rel, err := filepath.Rel(g.rootDir, f.path)
					if err != nil {
						return nil, err
					}
					f.label = filepath.ToSlash(rel)
				} else {
					f.label = filepath.Base(f.path)
				}
			}
		}
		groups = append(groups, g)
	}
	sort.Slice(groups, func(i, j int) bool {
		return groups[i].relDir < groups[j].relDir
	})
	return groups, nil
}

func isAlwaysIgnoredDir(name string) bool {
	switch name {
	case ".git", "vendor", "testdata", "node_modules":
		return true
	default:
		return false
	}
}

func shouldSkipDir(name, relSlash string, allowedDotDirs map[string]struct{}) bool {
	if isAlwaysIgnoredDir(name) {
		return true
	}
	if strings.HasPrefix(name, ".") {
		if allowedDotDirs == nil {
			return true
		}
		_, allowed := allowedDotDirs[relSlash]
		return !allowed
	}
	return false
}

func parseGoModPath(goModFile string) (string, error) {
	f, err := os.Open(goModFile)
	if err != nil {
		return "", err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if idx := strings.Index(line, "//"); idx >= 0 {
			line = line[:idx]
		}
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "module") {
			continue
		}
		rest := line[len("module"):]
		if len(rest) == 0 || (rest[0] != ' ' && rest[0] != '\t') {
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
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", nil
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

func prepareGroup(g *moduleGroup) ([]depEdge, error) {
	if err := parseGroupPass1(g); err != nil {
		return nil, err
	}
	resolveGroupImports(g)
	assignStructClassNames(g)
	return analyzeDependenciesPass2(g), nil
}

func buildPackageReport(g *moduleGroup, edges []depEdge, scope, inDiff map[string]bool) PackageReport {
	files := make([]FileNode, 0)
	for _, dir := range g.pkgDirs {
		for _, f := range g.pkgs[dir].files {
			if scope != nil && !scope[f.label] {
				continue
			}
			files = append(files, FileNode{
				Label:  f.label,
				Path:   f.repoPath,
				InDiff: inDiff[f.label],
			})
		}
	}
	sort.Slice(files, func(i, j int) bool {
		return files[i].Label < files[j].Label
	})

	labels := make([]string, len(files))
	for i, f := range files {
		labels[i] = f.Label
	}
	cycles := detectCycles(labels, edges)
	structs, structFiles, compositions, dependencies := analyzeStructs(g, scope, inDiff)

	return PackageReport{
		Dir:          g.relDir,
		DepGraph:     renderDepGraph(files, edges, scope != nil),
		ClassDiagram: renderClassDiagram(structs, compositions, dependencies),
		Files:        files,
		StructFiles:  structFiles,
		Cycles:       cycles,
	}
}

func parseGroupPass1(g *moduleGroup) error {
	fset := token.NewFileSet()
	for _, dir := range g.pkgDirs {
		pkg := g.pkgs[dir]
		for _, f := range pkg.files {
			astFile, err := parser.ParseFile(fset, f.path, nil, 0)
			if err != nil {
				return fmt.Errorf("parse %s: %w", f.path, err)
			}
			f.astFile = astFile
			if pkg.pkgName == "" && astFile.Name != nil {
				pkg.pkgName = astFile.Name.Name
			}

			for _, decl := range astFile.Decls {
				switch d := decl.(type) {
				case *ast.GenDecl:
					for _, spec := range d.Specs {
						switch s := spec.(type) {
						case *ast.TypeSpec:
							if s.Name != nil && s.Name.Name != "_" {
								if _, exists := pkg.topLevelSymbols[s.Name.Name]; !exists {
									pkg.topLevelSymbols[s.Name.Name] = f.label
								}
								if st, ok := s.Type.(*ast.StructType); ok {
									pkg.structs = append(pkg.structs, &parsedStruct{
										pkg:        pkg,
										file:       f,
										name:       s.Name.Name,
										structType: st,
									})
								}
							}
						case *ast.ValueSpec:
							for _, name := range s.Names {
								if name != nil && name.Name != "_" {
									if _, exists := pkg.topLevelSymbols[name.Name]; !exists {
										pkg.topLevelSymbols[name.Name] = f.label
									}
								}
							}
						}
					}
				case *ast.FuncDecl:
					if d.Recv == nil {
						if d.Name != nil && d.Name.Name != "_" && d.Name.Name != "init" {
							if _, exists := pkg.topLevelSymbols[d.Name.Name]; !exists {
								pkg.topLevelSymbols[d.Name.Name] = f.label
							}
						}
					} else if len(d.Recv.List) > 0 {
						recvName := extractBaseTypeName(d.Recv.List[0].Type)
						if recvName != "" && d.Name != nil && d.Name.Name != "_" {
							pkg.methodsByRecv[recvName] = append(pkg.methodsByRecv[recvName], &parsedMethod{
								pkg:      pkg,
								file:     f,
								recvName: recvName,
								decl:     d,
							})
						}
					}
				}
			}
		}
	}
	return nil
}

func resolveGroupImports(g *moduleGroup) {
	for _, dir := range g.pkgDirs {
		pkg := g.pkgs[dir]
		for _, f := range pkg.files {
			for _, imp := range f.astFile.Imports {
				impPath, err := strconv.Unquote(imp.Path.Value)
				if err != nil {
					continue
				}
				targetPkg := g.pkgByImportPath[impPath]
				var explicit string
				if imp.Name != nil {
					explicit = imp.Name.Name
				}

				switch explicit {
				case "_":
					if targetPkg != nil && targetPkg != pkg {
						f.blankImports = append(f.blankImports, &internalImportRef{
							alias: "_",
							pkg:   targetPkg,
						})
					}
				case ".":
					if targetPkg != nil && targetPkg != pkg {
						f.dotImports = append(f.dotImports, &internalImportRef{
							alias: ".",
							pkg:   targetPkg,
						})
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
						if targetPkg != nil && targetPkg != pkg {
							f.internalImports[alias] = &internalImportRef{
								alias: alias,
								pkg:   targetPkg,
							}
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
		parent := path.Base(path.Dir(impPath))
		if parent != "." && parent != "/" && parent != "" {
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
	pkgNameCounts := make(map[string]int)
	for _, dir := range g.pkgDirs {
		pkg := g.pkgs[dir]
		pkgNameCounts[pkg.pkgName]++
	}
	for _, dir := range g.pkgDirs {
		pkg := g.pkgs[dir]
		prefix := ""
		if g.multiPkg {
			if pkgNameCounts[pkg.pkgName] == 1 && pkg.pkgName != "" {
				prefix = sanitizeClassIdent(pkg.pkgName)
			} else if pkg.relDir != "." && pkg.relDir != "" {
				prefix = sanitizeClassIdent(pkg.relDir)
			} else {
				prefix = sanitizeClassIdent(pkg.pkgName)
			}
		}
		for _, st := range pkg.structs {
			className := sanitizeClassIdent(st.name)
			if g.multiPkg && prefix != "" {
				className = prefix + "_" + className
			}
			g.structClassName[structKey{pkgDir: pkg.dir, name: st.name}] = className
		}
	}
}

func sanitizeClassIdent(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' {
			b.WriteByte(c)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "Type"
	}
	return b.String()
}

type scopeStack struct {
	frames []map[string]struct{}
}

func (s *scopeStack) push() {
	s.frames = append(s.frames, make(map[string]struct{}))
}

func (s *scopeStack) pop() {
	s.frames = s.frames[:len(s.frames)-1]
}

func (s *scopeStack) declare(name string) {
	if name == "" || name == "_" || len(s.frames) == 0 {
		return
	}
	s.frames[len(s.frames)-1][name] = struct{}{}
}

func (s *scopeStack) isShadowed(name string) bool {
	for i := len(s.frames) - 1; i >= 0; i-- {
		if _, ok := s.frames[i][name]; ok {
			return true
		}
	}
	return false
}

func (s *scopeStack) depth() int {
	return len(s.frames)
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

func analyzeDependenciesPass2(g *moduleGroup) []depEdge {
	edgeSyms := make(map[edgeKey]map[string]struct{})

	for _, dir := range g.pkgDirs {
		pkg := g.pkgs[dir]
		for _, f := range pkg.files {
			w := &refWalker{
				pkg:      pkg,
				file:     f,
				edgeSyms: edgeSyms,
			}
			for _, decl := range f.astFile.Decls {
				w.walkDecl(decl)
			}

			addFallbackImport := func(ref *internalImportRef) {
				if ref.matched || len(ref.pkg.files) == 0 {
					return
				}
				target := ref.pkg.files[0].label
				relPkg := ref.pkg.relDir
				if relPkg == "." || relPkg == "" {
					relPkg = ref.pkg.pkgName
				}
				w.addEdge(target, "import "+relPkg)
			}

			aliases := make([]string, 0, len(f.internalImports))
			for alias := range f.internalImports {
				aliases = append(aliases, alias)
			}
			sort.Strings(aliases)
			for _, alias := range aliases {
				addFallbackImport(f.internalImports[alias])
			}
			for _, ref := range f.dotImports {
				addFallbackImport(ref)
			}
			for _, ref := range f.blankImports {
				addFallbackImport(ref)
			}
		}
	}

	edges := make([]depEdge, 0, len(edgeSyms))
	for k, symSet := range edgeSyms {
		syms := make([]string, 0, len(symSet))
		for sym := range symSet {
			syms = append(syms, sym)
		}
		sort.Strings(syms)
		edges = append(edges, depEdge{
			from:    k.from,
			to:      k.to,
			symbols: syms,
		})
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].from != edges[j].from {
			return edges[i].from < edges[j].from
		}
		return edges[i].to < edges[j].to
	})
	return edges
}

func (w *refWalker) addEdge(targetFile, symbol string) {
	if targetFile == "" || targetFile == w.file.label {
		return
	}
	k := edgeKey{from: w.file.label, to: targetFile}
	set, ok := w.edgeSyms[k]
	if !ok {
		set = make(map[string]struct{})
		w.edgeSyms[k] = set
	}
	set[symbol] = struct{}{}
}

func (w *refWalker) walkDecl(decl ast.Decl) {
	switch d := decl.(type) {
	case *ast.GenDecl:
		for _, spec := range d.Specs {
			switch s := spec.(type) {
			case *ast.TypeSpec:
				if w.scopes.depth() > 0 && s.Name != nil {
					w.scopes.declare(s.Name.Name)
				}
				if s.TypeParams != nil {
					w.scopes.push()
					declareFieldNames(&w.scopes, s.TypeParams)
					w.walkFieldTypes(s.TypeParams)
					w.walkExpr(s.Type)
					w.scopes.pop()
				} else {
					w.walkExpr(s.Type)
				}
			case *ast.ValueSpec:
				w.walkExpr(s.Type)
				for _, val := range s.Values {
					w.walkExpr(val)
				}
				if w.scopes.depth() > 0 {
					for _, name := range s.Names {
						if name != nil {
							w.scopes.declare(name.Name)
						}
					}
				}
			}
		}
	case *ast.FuncDecl:
		w.scopes.push()
		if d.Recv != nil {
			for _, field := range d.Recv.List {
				w.walkReceiverType(field.Type)
			}
			declareFieldNames(&w.scopes, d.Recv)
		}
		if d.Type != nil {
			if d.Type.TypeParams != nil {
				declareFieldNames(&w.scopes, d.Type.TypeParams)
				w.walkFieldTypes(d.Type.TypeParams)
			}
			w.walkFieldTypes(d.Type.Params)
			w.walkFieldTypes(d.Type.Results)
			declareFieldNames(&w.scopes, d.Type.Params)
			declareFieldNames(&w.scopes, d.Type.Results)
		}
		if d.Body != nil {
			for _, stmt := range d.Body.List {
				w.walkStmt(stmt)
			}
		}
		w.scopes.pop()
	}
}

func (w *refWalker) walkReceiverType(expr ast.Expr) {
	for {
		switch e := expr.(type) {
		case *ast.StarExpr:
			expr = e.X
		case *ast.ParenExpr:
			expr = e.X
		case *ast.IndexExpr:
			if id, ok := e.Index.(*ast.Ident); ok {
				w.scopes.declare(id.Name)
			}
			expr = e.X
		case *ast.IndexListExpr:
			for _, idx := range e.Indices {
				if id, ok := idx.(*ast.Ident); ok {
					w.scopes.declare(id.Name)
				}
			}
			expr = e.X
		default:
			w.walkExpr(expr)
			return
		}
	}
}

func declareFieldNames(scopes *scopeStack, fields *ast.FieldList) {
	if fields == nil {
		return
	}
	for _, f := range fields.List {
		for _, name := range f.Names {
			if name != nil {
				scopes.declare(name.Name)
			}
		}
	}
}

func (w *refWalker) walkFieldTypes(fields *ast.FieldList) {
	if fields == nil {
		return
	}
	for _, f := range fields.List {
		w.walkExpr(f.Type)
	}
}

func (w *refWalker) walkStmt(stmt ast.Stmt) {
	if stmt == nil {
		return
	}
	switch s := stmt.(type) {
	case *ast.DeclStmt:
		w.walkDecl(s.Decl)
	case *ast.LabeledStmt:
		w.walkStmt(s.Stmt)
	case *ast.ExprStmt:
		w.walkExpr(s.X)
	case *ast.SendStmt:
		w.walkExpr(s.Chan)
		w.walkExpr(s.Value)
	case *ast.IncDecStmt:
		w.walkExpr(s.X)
	case *ast.AssignStmt:
		for _, rhs := range s.Rhs {
			w.walkExpr(rhs)
		}
		if s.Tok == token.DEFINE {
			for _, lhs := range s.Lhs {
				if id, ok := lhs.(*ast.Ident); ok {
					w.scopes.declare(id.Name)
				} else {
					w.walkExpr(lhs)
				}
			}
		} else {
			for _, lhs := range s.Lhs {
				w.walkExpr(lhs)
			}
		}
	case *ast.GoStmt:
		w.walkExpr(s.Call)
	case *ast.DeferStmt:
		w.walkExpr(s.Call)
	case *ast.ReturnStmt:
		for _, res := range s.Results {
			w.walkExpr(res)
		}
	case *ast.BlockStmt:
		w.scopes.push()
		for _, sub := range s.List {
			w.walkStmt(sub)
		}
		w.scopes.pop()
	case *ast.IfStmt:
		w.scopes.push()
		w.walkStmt(s.Init)
		w.walkExpr(s.Cond)
		w.walkStmt(s.Body)
		w.walkStmt(s.Else)
		w.scopes.pop()
	case *ast.CaseClause:
		w.scopes.push()
		for _, expr := range s.List {
			w.walkExpr(expr)
		}
		for _, sub := range s.Body {
			w.walkStmt(sub)
		}
		w.scopes.pop()
	case *ast.SwitchStmt:
		w.scopes.push()
		w.walkStmt(s.Init)
		w.walkExpr(s.Tag)
		w.walkStmt(s.Body)
		w.scopes.pop()
	case *ast.TypeSwitchStmt:
		w.scopes.push()
		w.walkStmt(s.Init)
		w.walkStmt(s.Assign)
		w.walkStmt(s.Body)
		w.scopes.pop()
	case *ast.CommClause:
		w.scopes.push()
		w.walkStmt(s.Comm)
		for _, sub := range s.Body {
			w.walkStmt(sub)
		}
		w.scopes.pop()
	case *ast.SelectStmt:
		w.walkStmt(s.Body)
	case *ast.ForStmt:
		w.scopes.push()
		w.walkStmt(s.Init)
		w.walkExpr(s.Cond)
		w.walkStmt(s.Post)
		w.walkStmt(s.Body)
		w.scopes.pop()
	case *ast.RangeStmt:
		w.scopes.push()
		w.walkExpr(s.X)
		if s.Tok == token.DEFINE {
			if id, ok := s.Key.(*ast.Ident); ok {
				w.scopes.declare(id.Name)
			} else {
				w.walkExpr(s.Key)
			}
			if id, ok := s.Value.(*ast.Ident); ok {
				w.scopes.declare(id.Name)
			} else {
				w.walkExpr(s.Value)
			}
		} else {
			w.walkExpr(s.Key)
			w.walkExpr(s.Value)
		}
		w.walkStmt(s.Body)
		w.scopes.pop()
	}
}

func (w *refWalker) walkExpr(expr ast.Expr) {
	if expr == nil {
		return
	}
	switch e := expr.(type) {
	case *ast.Ident:
		w.handleIdent(e.Name)
	case *ast.Ellipsis:
		w.walkExpr(e.Elt)
	case *ast.FuncLit:
		w.scopes.push()
		if e.Type != nil {
			w.walkFieldTypes(e.Type.Params)
			w.walkFieldTypes(e.Type.Results)
			declareFieldNames(&w.scopes, e.Type.Params)
			declareFieldNames(&w.scopes, e.Type.Results)
		}
		if e.Body != nil {
			for _, sub := range e.Body.List {
				w.walkStmt(sub)
			}
		}
		w.scopes.pop()
	case *ast.CompositeLit:
		w.walkExpr(e.Type)
		for _, elt := range e.Elts {
			w.walkExpr(elt)
		}
	case *ast.ParenExpr:
		w.walkExpr(e.X)
	case *ast.SelectorExpr:
		if id, ok := e.X.(*ast.Ident); ok && !w.scopes.isShadowed(id.Name) {
			if ref, isInternal := w.file.internalImports[id.Name]; isInternal {
				if targetFile, exists := ref.pkg.topLevelSymbols[e.Sel.Name]; exists {
					ref.matched = true
					w.addEdge(targetFile, id.Name+"."+e.Sel.Name)
				}
				return
			}
			if _, isImport := w.file.allImportNames[id.Name]; isImport {
				return
			}
		}
		w.walkExpr(e.X)
	case *ast.IndexExpr:
		w.walkExpr(e.X)
		w.walkExpr(e.Index)
	case *ast.IndexListExpr:
		w.walkExpr(e.X)
		for _, idx := range e.Indices {
			w.walkExpr(idx)
		}
	case *ast.SliceExpr:
		w.walkExpr(e.X)
		w.walkExpr(e.Low)
		w.walkExpr(e.High)
		w.walkExpr(e.Max)
	case *ast.TypeAssertExpr:
		w.walkExpr(e.X)
		w.walkExpr(e.Type)
	case *ast.CallExpr:
		w.walkExpr(e.Fun)
		for _, arg := range e.Args {
			w.walkExpr(arg)
		}
	case *ast.StarExpr:
		w.walkExpr(e.X)
	case *ast.UnaryExpr:
		w.walkExpr(e.X)
	case *ast.BinaryExpr:
		w.walkExpr(e.X)
		w.walkExpr(e.Y)
	case *ast.KeyValueExpr:
		if _, isIdent := e.Key.(*ast.Ident); !isIdent {
			w.walkExpr(e.Key)
		}
		w.walkExpr(e.Value)
	case *ast.ArrayType:
		w.walkExpr(e.Len)
		w.walkExpr(e.Elt)
	case *ast.StructType:
		w.walkFieldTypes(e.Fields)
	case *ast.FuncType:
		if e.TypeParams != nil {
			w.scopes.push()
			declareFieldNames(&w.scopes, e.TypeParams)
			w.walkFieldTypes(e.TypeParams)
			w.walkFieldTypes(e.Params)
			w.walkFieldTypes(e.Results)
			w.scopes.pop()
		} else {
			w.walkFieldTypes(e.Params)
			w.walkFieldTypes(e.Results)
		}
	case *ast.InterfaceType:
		w.walkFieldTypes(e.Methods)
	case *ast.MapType:
		w.walkExpr(e.Key)
		w.walkExpr(e.Value)
	case *ast.ChanType:
		w.walkExpr(e.Value)
	}
}

func (w *refWalker) handleIdent(name string) {
	if name == "" || name == "_" {
		return
	}
	if w.scopes.isShadowed(name) {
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
		sort.Ints(adj[u])
	}

	sccs := tarjanSCC(n, adj)
	cycles := make([][]string, 0)
	seen := make(map[string]struct{})

	for _, scc := range sccs {
		if len(scc) < 2 {
			continue
		}
		sort.Ints(scc)
		inSCC := make(map[int]bool, len(scc))
		for _, v := range scc {
			inSCC[v] = true
		}

		for _, start := range scc {
			if len(cycles) >= maxCycles {
				break
			}
			blocked := make(map[int]bool, len(scc))
			blockMap := make(map[int][]int, len(scc))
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

			var circuit func(v int) bool
			circuit = func(v int) bool {
				if len(cycles) >= maxCycles {
					return false
				}
				found := false
				stack = append(stack, v)
				blocked[v] = true

				for _, w := range adj[v] {
					if !inSCC[w] || w < start {
						continue
					}
					if w == start {
						cycle := make([]string, len(stack))
						for i, idx := range stack {
							cycle[i] = nodes[idx]
						}
						key := strings.Join(cycle, "\x00")
						if _, dup := seen[key]; !dup {
							seen[key] = struct{}{}
							cycles = append(cycles, cycle)
						}
						found = true
						if len(cycles) >= maxCycles {
							break
						}
					} else if !blocked[w] {
						if circuit(w) {
							found = true
						}
						if len(cycles) >= maxCycles {
							break
						}
					}
				}

				if found {
					unblock(v)
				} else {
					for _, w := range adj[v] {
						if !inSCC[w] || w < start {
							continue
						}
						blockMap[w] = append(blockMap[w], v)
					}
				}
				stack = stack[:len(stack)-1]
				return found
			}

			circuit(start)
		}
		if len(cycles) >= maxCycles {
			break
		}
	}

	sort.Slice(cycles, func(i, j int) bool {
		a, b := cycles[i], cycles[j]
		minLen := len(a)
		if len(b) < minLen {
			minLen = len(b)
		}
		for k := 0; k < minLen; k++ {
			if a[k] != b[k] {
				return a[k] < b[k]
			}
		}
		return len(a) < len(b)
	})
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
				if lowlink[w] < lowlink[v] {
					lowlink[v] = lowlink[w]
				}
			} else if onStack[w] {
				if indices[w] < lowlink[v] {
					lowlink[v] = indices[w]
				}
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

	for v := 0; v < n; v++ {
		if indices[v] == -1 {
			strongConnect(v)
		}
	}
	return sccs
}

func analyzeStructs(g *moduleGroup, scope, inDiff map[string]bool) ([]structInfo, []FileNode, []structRel, []structDep) {
	structs := make([]structInfo, 0)
	structFilesByLabel := make(map[string]FileNode)
	scopedStructNames := make(map[string]bool)
	compSet := make(map[structRel]struct{})
	depMap := make(map[structRel]map[string]struct{})

	addDep := func(from, to, label string) {
		if from == to || to == "" {
			return
		}
		rel := structRel{from: from, to: to}
		labels, ok := depMap[rel]
		if !ok {
			labels = make(map[string]struct{})
			depMap[rel] = labels
		}
		labels[label] = struct{}{}
	}

	for _, dir := range g.pkgDirs {
		pkg := g.pkgs[dir]
		for _, ps := range pkg.structs {
			if scope != nil && !scope[ps.file.label] {
				continue
			}
			className := g.structClassName[structKey{pkgDir: pkg.dir, name: ps.name}]
			scopedStructNames[className] = true
			if _, exists := structFilesByLabel[ps.file.label]; !exists {
				structFilesByLabel[ps.file.label] = FileNode{
					Label:  ps.file.label,
					Path:   ps.file.repoPath,
					InDiff: inDiff[ps.file.label],
				}
			}
			info := structInfo{
				className: className,
			}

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
						refs := make(map[string]struct{})
						collectReferencedStructs(field.Type, pkg, ps.file, g, false, refs)
						for target := range refs {
							compSet[structRel{from: className, to: target}] = struct{}{}
						}
						continue
					}

					for _, name := range field.Names {
						info.fields = append(info.fields, structField{
							exported: ast.IsExported(name.Name),
							typeStr:  typeStr,
							name:     name.Name,
						})
					}

					if ft, isFunc := field.Type.(*ast.FuncType); isFunc {
						refs := make(map[string]struct{})
						collectFuncTypeRefs(ft, pkg, ps.file, g, refs)
						for target := range refs {
							for _, name := range field.Names {
								addDep(className, target, name.Name)
							}
						}
					} else {
						compRefs := make(map[string]struct{})
						collectReferencedStructs(field.Type, pkg, ps.file, g, false, compRefs)
						for target := range compRefs {
							compSet[structRel{from: className, to: target}] = struct{}{}
						}

						funcRefs := make(map[string]struct{})
						collectNestedFuncRefs(field.Type, pkg, ps.file, g, funcRefs)
						for target := range funcRefs {
							for _, name := range field.Names {
								addDep(className, target, name.Name)
							}
						}
					}
				}
			}

			for _, pm := range pkg.methodsByRecv[ps.name] {
				if scope != nil && !scope[pm.file.label] {
					continue
				}
				methodName := pm.decl.Name.Name
				info.methods = append(info.methods, structMethod{
					exported: ast.IsExported(methodName),
					name:     methodName,
					params:   formatParams(pm.decl.Type.Params),
					returns:  formatReturns(pm.decl.Type.Results),
				})
				refs := make(map[string]struct{})
				collectFuncTypeRefs(pm.decl.Type, pm.pkg, pm.file, g, refs)
				for target := range refs {
					addDep(className, target, methodName)
				}
			}

			sort.Slice(info.methods, func(i, j int) bool {
				return info.methods[i].name < info.methods[j].name
			})
			structs = append(structs, info)
		}
	}

	sort.Slice(structs, func(i, j int) bool {
		return structs[i].className < structs[j].className
	})

	structFiles := make([]FileNode, 0, len(structFilesByLabel))
	for _, fn := range structFilesByLabel {
		structFiles = append(structFiles, fn)
	}
	sort.Slice(structFiles, func(i, j int) bool {
		return structFiles[i].Label < structFiles[j].Label
	})

	compositions := make([]structRel, 0, len(compSet))
	for rel := range compSet {
		if !scopedStructNames[rel.from] || !scopedStructNames[rel.to] {
			continue
		}
		compositions = append(compositions, rel)
	}
	sort.Slice(compositions, func(i, j int) bool {
		if compositions[i].from != compositions[j].from {
			return compositions[i].from < compositions[j].from
		}
		return compositions[i].to < compositions[j].to
	})

	dependencies := make([]structDep, 0, len(depMap))
	for rel, labelSet := range depMap {
		if !scopedStructNames[rel.from] || !scopedStructNames[rel.to] {
			continue
		}
		labels := make([]string, 0, len(labelSet))
		for l := range labelSet {
			labels = append(labels, l)
		}
		sort.Strings(labels)
		dependencies = append(dependencies, structDep{
			from:   rel.from,
			to:     rel.to,
			labels: labels,
		})
	}
	sort.Slice(dependencies, func(i, j int) bool {
		if dependencies[i].from != dependencies[j].from {
			return dependencies[i].from < dependencies[j].from
		}
		return dependencies[i].to < dependencies[j].to
	})

	return structs, structFiles, compositions, dependencies
}

func collectFuncTypeRefs(ft *ast.FuncType, pkg *analyzedPkg, file *analyzedFile, g *moduleGroup, out map[string]struct{}) {
	if ft == nil {
		return
	}
	if ft.Params != nil {
		for _, f := range ft.Params.List {
			collectReferencedStructs(f.Type, pkg, file, g, true, out)
		}
	}
	if ft.Results != nil {
		for _, f := range ft.Results.List {
			collectReferencedStructs(f.Type, pkg, file, g, true, out)
		}
	}
}

func collectNestedFuncRefs(expr ast.Expr, pkg *analyzedPkg, file *analyzedFile, g *moduleGroup, out map[string]struct{}) {
	if expr == nil {
		return
	}
	switch e := expr.(type) {
	case *ast.FuncType:
		collectFuncTypeRefs(e, pkg, file, g, out)
	case *ast.StarExpr:
		collectNestedFuncRefs(e.X, pkg, file, g, out)
	case *ast.ArrayType:
		collectNestedFuncRefs(e.Elt, pkg, file, g, out)
	case *ast.MapType:
		collectNestedFuncRefs(e.Key, pkg, file, g, out)
		collectNestedFuncRefs(e.Value, pkg, file, g, out)
	case *ast.ChanType:
		collectNestedFuncRefs(e.Value, pkg, file, g, out)
	case *ast.ParenExpr:
		collectNestedFuncRefs(e.X, pkg, file, g, out)
	case *ast.IndexExpr:
		collectNestedFuncRefs(e.X, pkg, file, g, out)
		collectNestedFuncRefs(e.Index, pkg, file, g, out)
	case *ast.IndexListExpr:
		collectNestedFuncRefs(e.X, pkg, file, g, out)
		for _, idx := range e.Indices {
			collectNestedFuncRefs(idx, pkg, file, g, out)
		}
	}
}

func collectReferencedStructs(expr ast.Expr, pkg *analyzedPkg, file *analyzedFile, g *moduleGroup, includeFunc bool, out map[string]struct{}) {
	if expr == nil {
		return
	}
	switch e := expr.(type) {
	case *ast.Ident:
		if className, ok := g.structClassName[structKey{pkgDir: pkg.dir, name: e.Name}]; ok {
			out[className] = struct{}{}
			return
		}
		if ast.IsExported(e.Name) {
			for _, ref := range file.dotImports {
				if className, ok := g.structClassName[structKey{pkgDir: ref.pkg.dir, name: e.Name}]; ok {
					out[className] = struct{}{}
				}
			}
		}
	case *ast.SelectorExpr:
		if id, ok := e.X.(*ast.Ident); ok {
			if ref, isInternal := file.internalImports[id.Name]; isInternal {
				if className, ok := g.structClassName[structKey{pkgDir: ref.pkg.dir, name: e.Sel.Name}]; ok {
					out[className] = struct{}{}
				}
			}
		}
	case *ast.StarExpr:
		collectReferencedStructs(e.X, pkg, file, g, includeFunc, out)
	case *ast.ArrayType:
		collectReferencedStructs(e.Elt, pkg, file, g, includeFunc, out)
	case *ast.MapType:
		collectReferencedStructs(e.Key, pkg, file, g, includeFunc, out)
		collectReferencedStructs(e.Value, pkg, file, g, includeFunc, out)
	case *ast.ChanType:
		collectReferencedStructs(e.Value, pkg, file, g, includeFunc, out)
	case *ast.Ellipsis:
		collectReferencedStructs(e.Elt, pkg, file, g, includeFunc, out)
	case *ast.ParenExpr:
		collectReferencedStructs(e.X, pkg, file, g, includeFunc, out)
	case *ast.IndexExpr:
		collectReferencedStructs(e.X, pkg, file, g, includeFunc, out)
		collectReferencedStructs(e.Index, pkg, file, g, includeFunc, out)
	case *ast.IndexListExpr:
		collectReferencedStructs(e.X, pkg, file, g, includeFunc, out)
		for _, idx := range e.Indices {
			collectReferencedStructs(idx, pkg, file, g, includeFunc, out)
		}
	case *ast.StructType:
		if e.Fields != nil {
			for _, f := range e.Fields.List {
				collectReferencedStructs(f.Type, pkg, file, g, includeFunc, out)
			}
		}
	case *ast.FuncType:
		if includeFunc {
			collectFuncTypeRefs(e, pkg, file, g, out)
		}
	}
}

func extractBaseTypeName(expr ast.Expr) string {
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
		case *ast.Ident:
			return e.Name
		default:
			return ""
		}
	}
}

func extractEmbeddedName(expr ast.Expr) string {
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
		case *ast.Ident:
			return e.Name
		case *ast.SelectorExpr:
			return e.Sel.Name
		default:
			return formatType(expr)
		}
	}
}

func formatType(expr ast.Expr) string {
	return sanitizeMermaidType(formatTypeExpr(expr, false))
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
		key := formatTypeExpr(e.Key, true)
		val := formatTypeExpr(e.Value, true)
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
		base := formatTypeExpr(e.X, inGeneric)
		idx := formatTypeExpr(e.Index, true)
		if inGeneric {
			return base + "[" + idx + "]"
		}
		return base + "~" + idx + "~"
	case *ast.IndexListExpr:
		base := formatTypeExpr(e.X, inGeneric)
		parts := make([]string, len(e.Indices))
		for i, idx := range e.Indices {
			parts[i] = formatTypeExpr(idx, true)
		}
		if inGeneric {
			return base + "[" + strings.Join(parts, ", ") + "]"
		}
		return base + "~" + strings.Join(parts, ", ") + "~"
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
		return sanitizeMermaidType(e.Value)
	case *ast.Ellipsis:
		return "..."
	case *ast.Ident:
		return sanitizeMermaidType(e.Name)
	case *ast.SelectorExpr:
		return sanitizeMermaidType(formatTypeExpr(e.X, true) + "." + e.Sel.Name)
	case *ast.BinaryExpr:
		return sanitizeMermaidType(formatArrayLen(e.X) + e.Op.String() + formatArrayLen(e.Y))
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
		if len(f.Names) <= 1 {
			parts = append(parts, t)
			continue
		}
		for range f.Names {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, ", ")
}

func sanitizeMermaidType(s string) string {
	s = strings.ReplaceAll(s, "\"", "")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\t", "")
	s = strings.ReplaceAll(s, "{", "")
	s = strings.ReplaceAll(s, "}", "")
	return strings.TrimSpace(s)
}
