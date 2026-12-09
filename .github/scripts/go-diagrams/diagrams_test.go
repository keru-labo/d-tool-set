package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", full, err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", full, err)
		}
	}
}

func assertNoNullJSON(t *testing.T, raw string) {
	t.Helper()
	if strings.Contains(raw, ":null") {
		t.Errorf("JSON output contains null slice/value:\n%s", raw)
	}
}

func assertBalancedTildes(t *testing.T, diagram string) {
	t.Helper()
	for _, line := range strings.Split(diagram, "\n") {
		if strings.Contains(line, "~~") {
			t.Errorf("diagram line contains nested/empty tilde syntax %q in:\n%s", line, diagram)
		}
		if strings.Count(line, "~")%2 != 0 {
			t.Errorf("diagram line has unbalanced tildes %q in:\n%s", line, diagram)
		}
	}
}

func TestClassDiagramAndMermaidTypeFormatting(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod": "module example.com/structs\n\ngo 1.22\n",
		"types.go": `package sample

type Box[T any] struct {
	Value T
}

type Pair[K comparable, V any] struct {
	Key K
	Val V
}

type Base struct {
	id int
}

type Item struct {
	Name string
}

type Event struct {
	Code int
}

type Payload struct {
	Raw [4]byte
}

type Container struct {
	*Base
	Items    []Item
	ByKey    map[string]*Item
	Events   <-chan Event
	Out      chan<- Event
	Bi       chan Event
	Wrapped  Box[Item]
	Mapped   Pair[string, Item]
	Meta     interface{}
	Reader   interface{ Read([]byte) (int, error) }
	Inline   struct{ X int }
	OnNotify func(p Payload) error
	count    int
}

func (c Container) Count() int {
	return c.count
}

func (c *Container) Reset() {}
`,
		"methods.go": `package sample

func (c *Container) Emit(e Event) (Payload, bool, error) {
	return Payload{}, false, nil
}

func (c *Container) Clone() *Container {
	return c
}
`,
	})

	report, err := GenerateReport(dir)
	if err != nil {
		t.Fatalf("GenerateReport failed: %v", err)
	}
	if len(report.Packages) != 1 {
		t.Fatalf("expected 1 package, got %d", len(report.Packages))
	}
	pkg := report.Packages[0]
	if pkg.Dir != "." {
		t.Errorf("expected dir '.', got %q", pkg.Dir)
	}

	wantFiles := []FileNode{
		{Label: "methods.go", Path: "methods.go", InDiff: false},
		{Label: "types.go", Path: "types.go", InDiff: false},
	}
	if !reflect.DeepEqual(pkg.Files, wantFiles) {
		t.Errorf("Files = %+v, want %+v", pkg.Files, wantFiles)
	}

	wantStructFiles := []FileNode{
		{Label: "types.go", Path: "types.go", InDiff: false},
	}
	if !reflect.DeepEqual(pkg.StructFiles, wantStructFiles) {
		t.Errorf("StructFiles = %+v, want %+v", pkg.StructFiles, wantStructFiles)
	}

	wantDepGraph := strings.Join([]string{
		`graph LR`,
		`    f0["methods.go"]`,
		`    f1["types.go"]`,
		`    f0 -->|"Container, Event, Payload"| f1`,
	}, "\n")
	if pkg.DepGraph != wantDepGraph {
		t.Errorf("DepGraph =\n%s\nwant:\n%s", pkg.DepGraph, wantDepGraph)
	}

	assertBalancedTildes(t, pkg.ClassDiagram)

	for _, wantLine := range []string{
		"classDiagram",
		"    class Container {",
		"        +*Base Base",
		"        +Item[] Items",
		"        +map~string, *Item~ ByKey",
		"        +chan~Event~ Events",
		"        +chan~Event~ Out",
		"        +chan~Event~ Bi",
		"        +Box~Item~ Wrapped",
		"        +Pair~string, Item~ Mapped",
		"        +any Meta",
		"        +interface Reader",
		"        +struct Inline",
		"        +func OnNotify",
		"        -int count",
		"        +Clone() *Container",
		"        +Count() int",
		"        +Emit(e Event) Payload, bool, error",
		"        +Reset()",
		"    class Payload {",
		"        +byte[4] Raw",
		"    Container *-- Base",
		"    Container *-- Box",
		"    Container *-- Event",
		"    Container *-- Item",
		"    Container *-- Pair",
		"    Container ..> Event : Emit",
		"    Container ..> Payload : Emit, OnNotify",
	} {
		if !strings.Contains(pkg.ClassDiagram, wantLine) {
			t.Errorf("ClassDiagram missing line %q:\n%s", wantLine, pkg.ClassDiagram)
		}
	}
}

func TestNestedGenericsAvoidNestedTildes(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod": "module example.com/nested\n\ngo 1.22\n",
		"nested.go": `package nested

type Box[T any] struct {
	Val T
}

type Pair[K any, V any] struct {
	K K
	V V
}

type Complex struct {
	NestedMap    map[string]map[int]struct{}
	MapOfSlices  map[string][]map[int]string
	MapOfChan    map[string]chan int
	ChanOfMap    chan map[string]int
	BoxOfMap     Box[map[string]int]
	PairOfNested Pair[Box[int], map[string]chan bool]
	SliceOfMaps  []map[string]struct{}
}
`,
	})

	report, err := GenerateReport(dir)
	if err != nil {
		t.Fatalf("GenerateReport failed: %v", err)
	}
	cd := report.Packages[0].ClassDiagram
	assertBalancedTildes(t, cd)

	for _, wantLine := range []string{
		"        +map~string, map[int]struct~ NestedMap",
		"        +map~string, map[int]string[]~ MapOfSlices",
		"        +map~string, chan int~ MapOfChan",
		"        +chan~map[string]int~ ChanOfMap",
		"        +Box~map[string]int~ BoxOfMap",
		"        +Pair~Box[int], map[string]chan bool~ PairOfNested",
		"        +map~string, struct~[] SliceOfMaps",
	} {
		if !strings.Contains(cd, wantLine) {
			t.Errorf("ClassDiagram missing %q:\n%s", wantLine, cd)
		}
	}
}

func TestRenderDepGraphEmptyEdgeSymbolsAndEscaping(t *testing.T) {
	files := []FileNode{
		{Label: `a"1.go`, Path: `a"1.go`, InDiff: true},
		{Label: `b<2>.go`, Path: `b<2>.go`, InDiff: false},
	}
	edges := []depEdge{
		{from: `a"1.go`, to: `b<2>.go`, symbols: nil},
		{from: `b<2>.go`, to: `a"1.go`, symbols: []string{"S1", "S2", "S3", "S4", "S5", "S6"}},
	}

	gotScoped := renderDepGraph(files, edges, true)
	wantScoped := strings.Join([]string{
		`graph LR`,
		`    f0["a&quot;1.go"]`,
		`    f1["b&lt;2&gt;.go [影響]"]`,
		`    f0 --> f1`,
		`    f1 -->|"S1, S2, S3, S4, ... (+2)"| f0`,
	}, "\n")
	if gotScoped != wantScoped {
		t.Errorf("scoped DepGraph =\n%s\nwant:\n%s", gotScoped, wantScoped)
	}

	gotUnfiltered := renderDepGraph(files, edges, false)
	if strings.Contains(gotUnfiltered, "[影響]") {
		t.Errorf("unfiltered DepGraph must not contain [影響]:\n%s", gotUnfiltered)
	}
}

func TestNestedModuleAndStandaloneDirectoryGrouping(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"modA/go.mod":        "module example.com/a\n\ngo 1.22\n",
		"modA/a.go":          "package a\n\nfunc A() {}\n",
		"modA/submod/go.mod": "module example.com/sub\n\ngo 1.22\n",
		"modA/submod/s.go":   "package sub\n\nfunc S() {}\n",
		"standalone/solo.go": "package solo\n\nfunc Solo() {}\n",
	})

	report, err := GenerateReport(dir)
	if err != nil {
		t.Fatalf("GenerateReport failed: %v", err)
	}
	gotDirs := make([]string, len(report.Packages))
	for i, p := range report.Packages {
		gotDirs[i] = p.Dir
	}
	wantDirs := []string{"modA", "modA/submod", "standalone"}
	if !reflect.DeepEqual(gotDirs, wantDirs) {
		t.Fatalf("got package dirs %v, want %v", gotDirs, wantDirs)
	}
}

func TestNoStructsSerializesEmptyArraysNotNull(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod":  "module example.com/nostruct\n\ngo 1.22\n",
		"main.go": "package main\n\nfunc main() {}\n",
	})

	var stdout, stderr bytes.Buffer
	code := run([]string{"-root", dir}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d (stderr: %s)", code, stderr.String())
	}
	assertNoNullJSON(t, stdout.String())
	if !strings.Contains(stdout.String(), `"structFiles":[]`) {
		t.Errorf("expected empty structFiles array, got: %s", stdout.String())
	}
	if !strings.Contains(stdout.String(), `"cycles":[]`) {
		t.Errorf("expected empty cycles array, got: %s", stdout.String())
	}

	var report RepoReport
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(report.Packages) != 1 {
		t.Fatalf("expected 1 package, got %d", len(report.Packages))
	}
	pkg := report.Packages[0]
	if pkg.ClassDiagram != "" || len(pkg.StructFiles) != 0 || len(pkg.Cycles) != 0 {
		t.Errorf("expected empty classDiagram/structFiles/cycles, got %+v", pkg)
	}
}

func TestEmptyStructRendersCompactClassLine(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod":  "module example.com/empty\n\ngo 1.22\n",
		"main.go": "package main\n\ntype Marker struct{}\n",
	})

	var stdout, stderr bytes.Buffer
	code := run([]string{"-root", dir}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d (stderr: %s)", code, stderr.String())
	}
	assertNoNullJSON(t, stdout.String())

	var report RepoReport
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	wantClass := "classDiagram\n    class Marker"
	if report.Packages[0].ClassDiagram != wantClass {
		t.Errorf("ClassDiagram =\n%s\nwant:\n%s", report.Packages[0].ClassDiagram, wantClass)
	}
}

func TestSamePackageDepsAndShadowingImmunity(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod": "module example.com/shadow\n\ngo 1.22\n",
		"symbols.go": `package shadow

const (
	LocalVar = 1
	ParamSym = 2
	ResultSym = 3
	RangeSym = 4
	SwitchSym = 5
	FieldSym = 6
	LabelSym = 7
	RealRef1 = 8
	RealRef2 = 9
	RealRef3 = 10
	RealRef4 = 11
	RealRef5 = 12
	RealRef6 = 13
)

func fmt() {}
`,
		"shadowed.go": `package shadow

import "fmt"

type Holder struct {
	FieldSym int
}

func onlyShadowed(ParamSym int, items []int, x any) (ResultSym int) {
	LocalVar := 42
	_ = LocalVar
	_ = ParamSym
	ResultSym = 1

	for RangeSym := range items {
		_ = RangeSym
	}

	switch SwitchSym := x.(type) {
	case int:
		_ = SwitchSym
	}

	h := Holder{FieldSym: 10}
	_ = h.FieldSym

LabelSym:
	for i := 0; i < 1; i++ {
		break LabelSym
	}

	_, _ = fmt.Println("stdlib import shadows package symbol")
	return ResultSym
}
`,
		"caller.go": `package shadow

func useMany() int {
	return RealRef1 + RealRef2 + RealRef3 + RealRef4 + RealRef5 + RealRef6
}
`,
	})

	report, err := GenerateReport(dir)
	if err != nil {
		t.Fatalf("GenerateReport failed: %v", err)
	}
	if len(report.Packages) != 1 {
		t.Fatalf("expected 1 package, got %d", len(report.Packages))
	}

	wantDepGraph := strings.Join([]string{
		`graph LR`,
		`    f0["caller.go"]`,
		`    f1["shadowed.go"]`,
		`    f2["symbols.go"]`,
		`    f0 -->|"RealRef1, RealRef2, RealRef3, RealRef4, ... (+2)"| f2`,
	}, "\n")
	if report.Packages[0].DepGraph != wantDepGraph {
		t.Errorf("DepGraph =\n%s\nwant:\n%s", report.Packages[0].DepGraph, wantDepGraph)
	}
}

func TestCrossPackageModuleDependencies(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod": "module example.com/app\n\ngo 1.22\n",
		"cmd/main.go": `package main

import (
	"fmt"
	_ "example.com/app/pkg/boot"
	. "example.com/app/pkg/dotpkg"
	st "example.com/app/pkg/store"
)

type App struct {
	DB *st.Store
}

func (a *App) Load() st.Record {
	fmt.Println(DotValue)
	return st.NewRecord()
}
`,
		"pkg/boot/a.go": `package boot

func init() {}
`,
		"pkg/boot/b.go": `package boot

var unused = 1
`,
		"pkg/dotpkg/dot.go": `package dotpkg

const DotValue = "ok"
`,
		"pkg/store/factory.go": `package store

func NewRecord() Record {
	return Record{}
}
`,
		"pkg/store/store.go": `package store

type Store struct {
	DSN string
}

type Record struct {
	ID string
}
`,
	})

	report, err := GenerateReport(dir)
	if err != nil {
		t.Fatalf("GenerateReport failed: %v", err)
	}
	if len(report.Packages) != 1 {
		t.Fatalf("expected 1 grouped module report, got %d", len(report.Packages))
	}
	pkg := report.Packages[0]

	wantFiles := []FileNode{
		{Label: "cmd/main.go", Path: "cmd/main.go", InDiff: false},
		{Label: "pkg/boot/a.go", Path: "pkg/boot/a.go", InDiff: false},
		{Label: "pkg/boot/b.go", Path: "pkg/boot/b.go", InDiff: false},
		{Label: "pkg/dotpkg/dot.go", Path: "pkg/dotpkg/dot.go", InDiff: false},
		{Label: "pkg/store/factory.go", Path: "pkg/store/factory.go", InDiff: false},
		{Label: "pkg/store/store.go", Path: "pkg/store/store.go", InDiff: false},
	}
	if !reflect.DeepEqual(pkg.Files, wantFiles) {
		t.Errorf("Files = %+v, want %+v", pkg.Files, wantFiles)
	}

	wantStructFiles := []FileNode{
		{Label: "cmd/main.go", Path: "cmd/main.go", InDiff: false},
		{Label: "pkg/store/store.go", Path: "pkg/store/store.go", InDiff: false},
	}
	if !reflect.DeepEqual(pkg.StructFiles, wantStructFiles) {
		t.Errorf("StructFiles = %+v, want %+v", pkg.StructFiles, wantStructFiles)
	}

	wantDepGraph := strings.Join([]string{
		`graph LR`,
		`    f0["cmd/main.go"]`,
		`    f1["pkg/boot/a.go"]`,
		`    f2["pkg/boot/b.go"]`,
		`    f3["pkg/dotpkg/dot.go"]`,
		`    f4["pkg/store/factory.go"]`,
		`    f5["pkg/store/store.go"]`,
		`    f0 -->|"import pkg/boot"| f1`,
		`    f0 -->|"DotValue"| f3`,
		`    f0 -->|"st.NewRecord"| f4`,
		`    f0 -->|"st.Record, st.Store"| f5`,
		`    f4 -->|"Record"| f5`,
	}, "\n")
	if pkg.DepGraph != wantDepGraph {
		t.Errorf("DepGraph =\n%s\nwant:\n%s", pkg.DepGraph, wantDepGraph)
	}

	for _, wantLine := range []string{
		"    class main_App {",
		"    class store_Store {",
		"    class store_Record {",
		"    main_App *-- store_Store",
		"    main_App ..> store_Record : Load",
	} {
		if !strings.Contains(pkg.ClassDiagram, wantLine) {
			t.Errorf("ClassDiagram missing %q:\n%s", wantLine, pkg.ClassDiagram)
		}
	}
}

func TestCycleDetection(t *testing.T) {
	t.Run("two-file cycle", func(t *testing.T) {
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{
			"go.mod": "module example.com/c2\n\ngo 1.22\n",
			"b.go":   "package c2\n\nfunc B() { A() }\n",
			"a.go":   "package c2\n\nfunc A() { B() }\n",
		})

		report, err := GenerateReport(dir)
		if err != nil {
			t.Fatalf("GenerateReport failed: %v", err)
		}
		want := [][]string{{"a.go", "b.go"}}
		if !reflect.DeepEqual(report.Packages[0].Cycles, want) {
			t.Errorf("got cycles %v, want %v", report.Packages[0].Cycles, want)
		}
	})

	t.Run("three-file cycle rotated to smallest label", func(t *testing.T) {
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{
			"go.mod": "module example.com/c3\n\ngo 1.22\n",
			"c.go":   "package c3\n\nfunc C() { A() }\n",
			"a.go":   "package c3\n\nfunc A() { B() }\n",
			"b.go":   "package c3\n\nfunc B() { C() }\n",
		})

		report, err := GenerateReport(dir)
		if err != nil {
			t.Fatalf("GenerateReport failed: %v", err)
		}
		want := [][]string{{"a.go", "b.go", "c.go"}}
		if !reflect.DeepEqual(report.Packages[0].Cycles, want) {
			t.Errorf("got cycles %v, want %v", report.Packages[0].Cycles, want)
		}
	})

	t.Run("acyclic graph serializes cycles as empty array", func(t *testing.T) {
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{
			"go.mod": "module example.com/dag\n\ngo 1.22\n",
			"a.go":   "package dag\n\nfunc A() { B() }\n",
			"b.go":   "package dag\n\nfunc B() { C() }\n",
			"c.go":   "package dag\n\nfunc C() {}\n",
		})

		var stdout, stderr bytes.Buffer
		code := run([]string{"-root", dir}, strings.NewReader(""), &stdout, &stderr)
		if code != 0 {
			t.Fatalf("expected exit 0, got %d (stderr: %s)", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), `"cycles":[]`) {
			t.Errorf("expected JSON to contain %q, got: %s", `"cycles":[]`, stdout.String())
		}
		assertNoNullJSON(t, stdout.String())
	})
}

func TestScopedOneHopChain(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"pkg/go.mod": "module example.com/chain\n\ngo 1.22\n",
		"pkg/a.go": `package chain

type A struct {
	B B
}

func RunA() { RunB() }
`,
		"pkg/b.go": `package chain

type B struct {
	C C
}

type BExtra struct {
	X int
}

func RunB() { RunC() }
`,
		"pkg/c.go": `package chain

type C struct {
	D D
}

func RunC() { RunD() }
`,
		"pkg/d.go": `package chain

type D struct {
	Val int
}

func RunD() {}
`,
	})

	report, err := GenerateScopedReport(dir, []string{"./pkg\\b.go"})
	if err != nil {
		t.Fatalf("GenerateScopedReport failed: %v", err)
	}
	if len(report.Packages) != 1 {
		t.Fatalf("expected 1 package, got %d", len(report.Packages))
	}
	pkg := report.Packages[0]
	if pkg.Dir != "pkg" {
		t.Errorf("Dir = %q, want %q", pkg.Dir, "pkg")
	}

	wantFiles := []FileNode{
		{Label: "a.go", Path: "pkg/a.go", InDiff: false},
		{Label: "b.go", Path: "pkg/b.go", InDiff: true},
		{Label: "c.go", Path: "pkg/c.go", InDiff: false},
	}
	if !reflect.DeepEqual(pkg.Files, wantFiles) {
		t.Errorf("Files = %+v, want %+v", pkg.Files, wantFiles)
	}
	if !reflect.DeepEqual(pkg.StructFiles, wantFiles) {
		t.Errorf("StructFiles (deduplicated & sorted) = %+v, want %+v", pkg.StructFiles, wantFiles)
	}

	wantDepGraph := strings.Join([]string{
		`graph LR`,
		`    f0["a.go [影響]"]`,
		`    f1["b.go"]`,
		`    f2["c.go [影響]"]`,
		`    f0 -->|"B, RunB"| f1`,
		`    f1 -->|"C, RunC"| f2`,
	}, "\n")
	if pkg.DepGraph != wantDepGraph {
		t.Errorf("DepGraph =\n%s\nwant:\n%s", pkg.DepGraph, wantDepGraph)
	}

	for _, want := range []string{"class A {", "class B {", "class BExtra {", "class C {", "A *-- B", "B *-- C"} {
		if !strings.Contains(pkg.ClassDiagram, want) {
			t.Errorf("ClassDiagram missing %q:\n%s", want, pkg.ClassDiagram)
		}
	}
	if strings.Contains(pkg.ClassDiagram, "class D") || strings.Contains(pkg.ClassDiagram, "C *-- D") {
		t.Errorf("ClassDiagram should exclude out-of-scope D:\n%s", pkg.ClassDiagram)
	}
}

func TestScopedCycleDetection(t *testing.T) {
	t.Run("cycle inside scope is reported", func(t *testing.T) {
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{
			"go.mod": "module example.com/sc1\n\ngo 1.22\n",
			"a.go":   "package sc1\n\nfunc A() { B() }\n",
			"b.go":   "package sc1\n\nfunc B() { A() }\n",
			"z.go":   "package sc1\n\nfunc Z() {}\n",
		})

		report, err := GenerateScopedReport(dir, []string{"a.go"})
		if err != nil {
			t.Fatalf("GenerateScopedReport failed: %v", err)
		}
		want := [][]string{{"a.go", "b.go"}}
		if !reflect.DeepEqual(report.Packages[0].Cycles, want) {
			t.Errorf("Cycles = %v, want %v", report.Packages[0].Cycles, want)
		}
	})

	t.Run("cycle outside scope is omitted", func(t *testing.T) {
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{
			"go.mod": "module example.com/sc2\n\ngo 1.22\n",
			"a.go":   "package sc2\n\nfunc A() { B() }\n",
			"b.go":   "package sc2\n\nfunc B() { C() }\n",
			"c.go":   "package sc2\n\nfunc C() { D() }\n",
			"d.go":   "package sc2\n\nfunc D() { C() }\n",
		})

		report, err := GenerateScopedReport(dir, []string{"a.go"})
		if err != nil {
			t.Fatalf("GenerateScopedReport failed: %v", err)
		}
		if len(report.Packages[0].Cycles) != 0 {
			t.Errorf("expected no cycles in scope, got %v", report.Packages[0].Cycles)
		}
	})

	t.Run("cycle broken by excluding 2-hop node is omitted", func(t *testing.T) {
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{
			"go.mod": "module example.com/sc3\n\ngo 1.22\n",
			"a.go":   "package sc3\n\nfunc A() { B() }\n",
			"b.go":   "package sc3\n\nfunc B() { C() }\n",
			"c.go":   "package sc3\n\nfunc C() { D() }\n",
			"d.go":   "package sc3\n\nfunc D() { A() }\n",
		})

		report, err := GenerateScopedReport(dir, []string{"a.go"})
		if err != nil {
			t.Fatalf("GenerateScopedReport failed: %v", err)
		}
		pkg := report.Packages[0]
		wantFiles := []FileNode{
			{Label: "a.go", Path: "a.go", InDiff: true},
			{Label: "b.go", Path: "b.go", InDiff: false},
			{Label: "d.go", Path: "d.go", InDiff: false},
		}
		if !reflect.DeepEqual(pkg.Files, wantFiles) {
			t.Errorf("Files = %+v, want %+v", pkg.Files, wantFiles)
		}
		if len(pkg.Cycles) != 0 {
			t.Errorf("expected broken 4-cycle to report no cycles, got %v", pkg.Cycles)
		}
	})
}

func TestScopedStructsAndOutOfScopeMethods(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"app/go.mod": "module example.com/structs_scope\n\ngo 1.22\n",
		"app/b.go": `package app

type B struct {
	C *C
}
`,
		"app/c.go": `package app

type C struct {
	D *D
}

func (c *C) Kept() {}

func (c *C) ToOutOfScope() D {
	return D{}
}
`,
		"app/d.go": `package app

type D struct {
	ID int
}

func (c *C) OmittedMethod() D {
	return D{}
}
`,
		"app/helper.go": `package app

func Helper() {
	_ = B{}
}
`,
	})

	report, err := GenerateScopedReport(dir, []string{"app/b.go"})
	if err != nil {
		t.Fatalf("GenerateScopedReport failed: %v", err)
	}
	if len(report.Packages) != 1 {
		t.Fatalf("expected 1 package, got %d", len(report.Packages))
	}
	pkg := report.Packages[0]

	wantStructFiles := []FileNode{
		{Label: "b.go", Path: "app/b.go", InDiff: true},
		{Label: "c.go", Path: "app/c.go", InDiff: false},
	}
	if !reflect.DeepEqual(pkg.StructFiles, wantStructFiles) {
		t.Errorf("StructFiles = %+v, want %+v (helper.go has no structs)", pkg.StructFiles, wantStructFiles)
	}

	for _, want := range []string{"class B {", "class C {", "+Kept()", "+ToOutOfScope() D", "B *-- C"} {
		if !strings.Contains(pkg.ClassDiagram, want) {
			t.Errorf("ClassDiagram missing %q:\n%s", want, pkg.ClassDiagram)
		}
	}
	for _, unwanted := range []string{"class D", "OmittedMethod", "C *-- D", "C ..> D"} {
		if strings.Contains(pkg.ClassDiagram, unwanted) {
			t.Errorf("ClassDiagram unexpectedly contains %q:\n%s", unwanted, pkg.ClassDiagram)
		}
	}
}

func TestScopedDotDirAndIgnoredDirs(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		".github/tool/go.mod": "module example.com/gh\n\ngo 1.22\n",
		".github/tool/a.go":   "package tool\n\nfunc A() { B() }\n",
		".github/tool/b.go":   "package tool\n\nfunc B() {}\n",
		".github/tool/c.go":   "package tool\n\nfunc C() {}\n",
		".hidden/secret.go":   "package hidden\n\nfunc S() {}\n",
		"vendor/dep/dep.go":   "package dep\n\nfunc Dep() {}\n",
		"testdata/fix.go":     "package fix\n\nfunc Fix() {}\n",
		"node_modules/x/x.go": "package x\n\nfunc X() {}\n",
		".git/hooks/h.go":     "package hooks\n\nfunc H() {}\n",
	})

	report, err := GenerateScopedReport(dir, []string{
		".github/tool/a.go",
		"vendor/dep/dep.go",
		"testdata/fix.go",
		"node_modules/x/x.go",
		".git/hooks/h.go",
		"../outside.go",
	})
	if err != nil {
		t.Fatalf("GenerateScopedReport failed: %v", err)
	}
	if len(report.Packages) != 1 {
		t.Fatalf("expected 1 package (.github/tool), got %+v", report.Packages)
	}
	pkg := report.Packages[0]
	if pkg.Dir != ".github/tool" {
		t.Errorf("Dir = %q, want %q", pkg.Dir, ".github/tool")
	}
	wantFiles := []FileNode{
		{Label: "a.go", Path: ".github/tool/a.go", InDiff: true},
		{Label: "b.go", Path: ".github/tool/b.go", InDiff: false},
	}
	if !reflect.DeepEqual(pkg.Files, wantFiles) {
		t.Errorf("Files = %+v, want %+v", pkg.Files, wantFiles)
	}
	wantDepGraph := strings.Join([]string{
		`graph LR`,
		`    f0["a.go"]`,
		`    f1["b.go [影響]"]`,
		`    f0 -->|"B"| f1`,
	}, "\n")
	if pkg.DepGraph != wantDepGraph {
		t.Errorf("DepGraph =\n%s\nwant:\n%s", pkg.DepGraph, wantDepGraph)
	}
}

func TestScopedNoChangedGoFilesViaCLI(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod":              "module example.com/sample\n\ngo 1.22\n",
		"main.go":             "package main\n\nfunc main() {}\n",
		"main_test.go":        "package main\n",
		"README.md":           "# hi\n",
		"vendor/dep/dep.go":   "package dep\n",
		"testdata/fixture.go": "package fixture\n",
	})

	cases := []struct {
		name  string
		input string
	}{
		{name: "empty list", input: `[]`},
		{name: "only README", input: `["README.md"]`},
		{name: "only test file", input: `["main_test.go"]`},
		{name: "only ignored dirs", input: `["vendor/dep/dep.go","testdata/fixture.go",".git/a.go","node_modules/x/a.go"]`},
		{name: "only deleted nonexistent go file", input: `["deleted.go",".github/scripts/go-diagrams/missing.go"]`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run([]string{"-root", dir, "-changed-stdin"}, strings.NewReader(tc.input), &stdout, &stderr)
			if code != 0 {
				t.Fatalf("expected exit 0, got %d (stderr: %s)", code, stderr.String())
			}
			if stdout.String() != "{\"packages\":[]}\n" {
				t.Errorf("stdout = %q, want {\"packages\":[]}\\n", stdout.String())
			}
		})
	}
}

func TestEmptyOrIgnoredRepository(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"README.md":           "# No Go code\n",
		"foo_test.go":         "package main\n",
		".github/script.go":   "package main\nfunc main() {}\n",
		".hidden/pkg.go":      "package hidden\n",
		"vendor/dep/dep.go":   "package dep\n",
		"testdata/fixture.go": "package fixture\n",
		"node_modules/x/x.go": "package x\n",
		"empty_mod/go.mod":    "module example.com/empty\n\ngo 1.22\n",
		"empty_mod/a_test.go": "package empty\n",
	})

	var stdout, stderr bytes.Buffer
	code := run([]string{"-root", dir}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d (stderr: %s)", code, stderr.String())
	}
	if stdout.String() != "{\"packages\":[]}\n" {
		t.Errorf("expected {\"packages\":[]}\\n, got %q", stdout.String())
	}
}

func TestCLIErrorOnInvalidRoot(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"-root", filepath.Join(t.TempDir(), "does-not-exist")}, strings.NewReader(""), &stdout, &stderr)
	if code == 0 {
		t.Fatalf("expected non-zero exit code for missing root")
	}
	if stderr.Len() == 0 {
		t.Errorf("expected error message on stderr")
	}
}

func TestCLIErrorOnInvalidChangedStdinJSON(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name  string
		input string
	}{
		{name: "malformed json", input: `["a.go"`},
		{name: "empty stdin", input: ``},
		{name: "object instead of array", input: `{"files":[]}`},
		{name: "null instead of array", input: `null`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run([]string{"-root", dir, "-changed-stdin"}, strings.NewReader(tc.input), &stdout, &stderr)
			if code != 1 {
				t.Fatalf("expected exit 1, got %d (stdout: %s)", code, stdout.String())
			}
			if stderr.Len() == 0 {
				t.Errorf("expected error message on stderr")
			}
		})
	}
}

func TestRealRepoSmoke(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	transcribeDir := filepath.Join(repoRoot, "plugins", "d-tool-set", "tools", "transcribe")
	if _, err := os.Stat(transcribeDir); err != nil {
		t.Skipf("transcribe package not found at %s: %v", transcribeDir, err)
	}

	t.Run("unfiltered report includes transcribe full Mermaid graphs and cycles", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"-root", repoRoot}, strings.NewReader(""), &stdout, &stderr)
		if code != 0 {
			t.Fatalf("CLI failed with code %d: %s", code, stderr.String())
		}
		if !strings.HasSuffix(stdout.String(), "\n") {
			t.Errorf("expected trailing newline in CLI JSON output")
		}
		assertNoNullJSON(t, stdout.String())

		var report RepoReport
		if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
			t.Fatalf("unmarshal CLI JSON: %v", err)
		}

		var transcribe *PackageReport
		for i := range report.Packages {
			if report.Packages[i].Dir == "plugins/d-tool-set/tools/transcribe" {
				transcribe = &report.Packages[i]
				break
			}
		}
		if transcribe == nil {
			t.Fatalf("transcribe package not found in report: %+v", report.Packages)
		}

		wantCycles := [][]string{{"cache.go", "pipeline.go"}}
		if !reflect.DeepEqual(transcribe.Cycles, wantCycles) {
			t.Errorf("got cycles %v, want %v", transcribe.Cycles, wantCycles)
		}

		wantFiles := []FileNode{
			{Label: "cache.go", Path: "plugins/d-tool-set/tools/transcribe/cache.go", InDiff: false},
			{Label: "main.go", Path: "plugins/d-tool-set/tools/transcribe/main.go", InDiff: false},
			{Label: "pipeline.go", Path: "plugins/d-tool-set/tools/transcribe/pipeline.go", InDiff: false},
			{Label: "timecode.go", Path: "plugins/d-tool-set/tools/transcribe/timecode.go", InDiff: false},
		}
		if !reflect.DeepEqual(transcribe.Files, wantFiles) {
			t.Errorf("Files = %+v, want %+v", transcribe.Files, wantFiles)
		}
		if strings.Contains(transcribe.DepGraph, "[影響]") {
			t.Errorf("unfiltered DepGraph must not mark [影響]:\n%s", transcribe.DepGraph)
		}
		for _, want := range []string{
			`graph LR`,
			`f0["cache.go"]`,
			`f1["main.go"]`,
			`f2["pipeline.go"]`,
			`f3["timecode.go"]`,
			`f0 -->|"Result, Segment"| f2`,
			`f1 -->|"Config, ExecDeps, TimeRange, Transcribe"| f2`,
		} {
			if !strings.Contains(transcribe.DepGraph, want) {
				t.Errorf("DepGraph missing %q:\n%s", want, transcribe.DepGraph)
			}
		}
		assertBalancedTildes(t, transcribe.ClassDiagram)
		for _, want := range []string{
			"classDiagram",
			"Config *-- TimeRange",
			"Result *-- Segment",
			"FileCache ..> Result : Load, Save",
		} {
			if !strings.Contains(transcribe.ClassDiagram, want) {
				t.Errorf("ClassDiagram missing %q:\n%s", want, transcribe.ClassDiagram)
			}
		}
	})

	t.Run("scoped report on transcribe/main.go marks impact nodes and excludes cache.go", func(t *testing.T) {
		report, err := GenerateScopedReport(repoRoot, []string{"plugins/d-tool-set/tools/transcribe/main.go"})
		if err != nil {
			t.Fatalf("GenerateScopedReport failed: %v", err)
		}
		if len(report.Packages) != 1 {
			t.Fatalf("expected 1 package, got %+v", report.Packages)
		}
		pkg := report.Packages[0]
		if pkg.Dir != "plugins/d-tool-set/tools/transcribe" {
			t.Errorf("Dir = %q, want transcribe", pkg.Dir)
		}

		wantFiles := []FileNode{
			{Label: "main.go", Path: "plugins/d-tool-set/tools/transcribe/main.go", InDiff: true},
			{Label: "pipeline.go", Path: "plugins/d-tool-set/tools/transcribe/pipeline.go", InDiff: false},
			{Label: "timecode.go", Path: "plugins/d-tool-set/tools/transcribe/timecode.go", InDiff: false},
		}
		if !reflect.DeepEqual(pkg.Files, wantFiles) {
			t.Errorf("Files = %+v, want %+v", pkg.Files, wantFiles)
		}
		if len(pkg.Cycles) != 0 {
			t.Errorf("Cycles = %v, want empty", pkg.Cycles)
		}
		if !strings.Contains(pkg.DepGraph, `f0["main.go"]`) || !strings.Contains(pkg.DepGraph, `f1["pipeline.go [影響]"]`) {
			t.Errorf("unexpected scoped DepGraph:\n%s", pkg.DepGraph)
		}
		if strings.Contains(pkg.DepGraph, "cache.go") || strings.Contains(pkg.ClassDiagram, "FileCache") {
			t.Errorf("cache.go should be excluded from scoped report")
		}
		for _, sf := range pkg.StructFiles {
			if sf.Label == "cache.go" {
				t.Errorf("unexpected cache.go in StructFiles: %+v", pkg.StructFiles)
			}
		}
	})

	t.Run("scoped report on .github/scripts/go-diagrams produces valid Mermaid without nested tildes", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		input := `[".github/scripts/go-diagrams/main.go",".github/scripts/go-diagrams/analyze.go"]`
		code := run([]string{"-root", repoRoot, "-changed-stdin"}, strings.NewReader(input), &stdout, &stderr)
		if code != 0 {
			t.Fatalf("CLI failed with code %d: %s", code, stderr.String())
		}
		assertNoNullJSON(t, stdout.String())

		var report RepoReport
		if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
			t.Fatalf("unmarshal CLI JSON: %v", err)
		}
		if len(report.Packages) != 1 {
			t.Fatalf("expected 1 package (.github/scripts/go-diagrams), got %+v", report.Packages)
		}
		pkg := report.Packages[0]
		if pkg.Dir != ".github/scripts/go-diagrams" {
			t.Errorf("Dir = %q, want %q", pkg.Dir, ".github/scripts/go-diagrams")
		}
		wantFiles := []FileNode{
			{Label: "analyze.go", Path: ".github/scripts/go-diagrams/analyze.go", InDiff: true},
			{Label: "main.go", Path: ".github/scripts/go-diagrams/main.go", InDiff: true},
			{Label: "render.go", Path: ".github/scripts/go-diagrams/render.go", InDiff: false},
			{Label: "scope.go", Path: ".github/scripts/go-diagrams/scope.go", InDiff: false},
		}
		if !reflect.DeepEqual(pkg.Files, wantFiles) {
			t.Errorf("Files = %+v, want %+v", pkg.Files, wantFiles)
		}
		wantStructFiles := []FileNode{
			{Label: "analyze.go", Path: ".github/scripts/go-diagrams/analyze.go", InDiff: true},
		}
		if !reflect.DeepEqual(pkg.StructFiles, wantStructFiles) {
			t.Errorf("StructFiles = %+v, want %+v", pkg.StructFiles, wantStructFiles)
		}
		assertBalancedTildes(t, pkg.ClassDiagram)
		if !strings.Contains(pkg.ClassDiagram, "map~edgeKey, map[string]struct~ edgeSyms") {
			t.Errorf("expected refWalker.edgeSyms to format without nested tildes:\n%s", pkg.ClassDiagram)
		}
		wantCycles := [][]string{{"analyze.go", "render.go"}}
		if !reflect.DeepEqual(pkg.Cycles, wantCycles) {
			t.Errorf("Cycles = %v, want %v", pkg.Cycles, wantCycles)
		}
	})
}
