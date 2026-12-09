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

func findStruct(t *testing.T, pkg PackageReport, name string) StructNode {
	t.Helper()
	for _, s := range pkg.Structs {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("struct %q not found in %+v", name, pkg.Structs)
	return StructNode{}
}

func assertNoNullJSON(t *testing.T, raw string) {
	t.Helper()
	if strings.Contains(raw, ":null") {
		t.Errorf("JSON output contains null slice/value:\n%s", raw)
	}
}

func TestStructReportAndRelationships(t *testing.T) {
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

	wantEdges := []DepEdge{
		{From: "methods.go", To: "types.go", Symbols: []string{"Container", "Event", "Payload"}},
	}
	if !reflect.DeepEqual(pkg.Edges, wantEdges) {
		t.Errorf("Edges = %+v, want %+v", pkg.Edges, wantEdges)
	}

	container := findStruct(t, pkg, "Container")
	if container.File != "types.go" || container.Path != "types.go" || container.InDiff {
		t.Errorf("unexpected Container metadata: %+v", container)
	}
	wantFields := []StructField{
		{Exported: true, Type: "*Base", Name: "Base"},
		{Exported: true, Type: "[]Item", Name: "Items"},
		{Exported: true, Type: "map[string]*Item", Name: "ByKey"},
		{Exported: true, Type: "<-chan Event", Name: "Events"},
		{Exported: true, Type: "chan<- Event", Name: "Out"},
		{Exported: true, Type: "chan Event", Name: "Bi"},
		{Exported: true, Type: "Box[Item]", Name: "Wrapped"},
		{Exported: true, Type: "Pair[string, Item]", Name: "Mapped"},
		{Exported: true, Type: "any", Name: "Meta"},
		{Exported: true, Type: "interface", Name: "Reader"},
		{Exported: true, Type: "struct", Name: "Inline"},
		{Exported: true, Type: "func", Name: "OnNotify"},
		{Exported: false, Type: "int", Name: "count"},
	}
	if !reflect.DeepEqual(container.Fields, wantFields) {
		t.Errorf("Container.Fields =\n%+v\nwant:\n%+v", container.Fields, wantFields)
	}

	wantMethods := []StructMethod{
		{Exported: true, Name: "Clone", Params: "", Returns: "*Container"},
		{Exported: true, Name: "Count", Params: "", Returns: "int"},
		{Exported: true, Name: "Emit", Params: "e Event", Returns: "Payload, bool, error"},
		{Exported: true, Name: "Reset", Params: "", Returns: ""},
	}
	if !reflect.DeepEqual(container.Methods, wantMethods) {
		t.Errorf("Container.Methods =\n%+v\nwant:\n%+v", container.Methods, wantMethods)
	}

	payload := findStruct(t, pkg, "Payload")
	wantPayloadFields := []StructField{
		{Exported: true, Type: "[4]byte", Name: "Raw"},
	}
	if !reflect.DeepEqual(payload.Fields, wantPayloadFields) {
		t.Errorf("Payload.Fields = %+v, want %+v", payload.Fields, wantPayloadFields)
	}

	wantCompositions := []StructRel{
		{From: "Container", To: "Base"},
		{From: "Container", To: "Box"},
		{From: "Container", To: "Event"},
		{From: "Container", To: "Item"},
		{From: "Container", To: "Pair"},
	}
	if !reflect.DeepEqual(pkg.Compositions, wantCompositions) {
		t.Errorf("Compositions = %+v, want %+v", pkg.Compositions, wantCompositions)
	}

	wantDeps := []StructDep{
		{From: "Container", To: "Event", Labels: []string{"Emit"}},
		{From: "Container", To: "Payload", Labels: []string{"Emit", "OnNotify"}},
	}
	if !reflect.DeepEqual(pkg.Dependencies, wantDeps) {
		t.Errorf("Dependencies = %+v, want %+v", pkg.Dependencies, wantDeps)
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

	var report RepoReport
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(report.Packages) != 1 {
		t.Fatalf("expected 1 package, got %d", len(report.Packages))
	}
	pkg := report.Packages[0]
	if len(pkg.Structs) != 0 || len(pkg.Compositions) != 0 || len(pkg.Dependencies) != 0 || len(pkg.Edges) != 0 || len(pkg.Cycles) != 0 {
		t.Errorf("expected empty slices, got %+v", pkg)
	}
}

func TestEmptyStructFieldsAndMethodsSerializeAsEmptyArrays(t *testing.T) {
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
	if !strings.Contains(stdout.String(), `"fields":[]`) || !strings.Contains(stdout.String(), `"methods":[]`) {
		t.Errorf("expected empty fields and methods arrays, got: %s", stdout.String())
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

	wantEdges := []DepEdge{
		{
			From:    "caller.go",
			To:      "symbols.go",
			Symbols: []string{"RealRef1", "RealRef2", "RealRef3", "RealRef4", "RealRef5", "RealRef6"},
		},
	}
	if !reflect.DeepEqual(report.Packages[0].Edges, wantEdges) {
		t.Errorf("Edges = %+v, want %+v", report.Packages[0].Edges, wantEdges)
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

	wantEdges := []DepEdge{
		{From: "cmd/main.go", To: "pkg/boot/a.go", Symbols: []string{"import pkg/boot"}},
		{From: "cmd/main.go", To: "pkg/dotpkg/dot.go", Symbols: []string{"DotValue"}},
		{From: "cmd/main.go", To: "pkg/store/factory.go", Symbols: []string{"st.NewRecord"}},
		{From: "cmd/main.go", To: "pkg/store/store.go", Symbols: []string{"st.Record", "st.Store"}},
		{From: "pkg/store/factory.go", To: "pkg/store/store.go", Symbols: []string{"Record"}},
	}
	if !reflect.DeepEqual(pkg.Edges, wantEdges) {
		t.Errorf("Edges = %+v, want %+v", pkg.Edges, wantEdges)
	}

	appStruct := findStruct(t, pkg, "main_App")
	if appStruct.File != "cmd/main.go" || appStruct.Path != "cmd/main.go" {
		t.Errorf("unexpected main_App location: %+v", appStruct)
	}
	storeStruct := findStruct(t, pkg, "store_Store")
	if storeStruct.File != "pkg/store/store.go" || storeStruct.Path != "pkg/store/store.go" {
		t.Errorf("unexpected store_Store location: %+v", storeStruct)
	}
	recordStruct := findStruct(t, pkg, "store_Record")
	if recordStruct.File != "pkg/store/store.go" || recordStruct.Path != "pkg/store/store.go" {
		t.Errorf("unexpected store_Record location: %+v", recordStruct)
	}

	wantCompositions := []StructRel{
		{From: "main_App", To: "store_Store"},
	}
	if !reflect.DeepEqual(pkg.Compositions, wantCompositions) {
		t.Errorf("Compositions = %+v, want %+v", pkg.Compositions, wantCompositions)
	}

	wantDeps := []StructDep{
		{From: "main_App", To: "store_Record", Labels: []string{"Load"}},
	}
	if !reflect.DeepEqual(pkg.Dependencies, wantDeps) {
		t.Errorf("Dependencies = %+v, want %+v", pkg.Dependencies, wantDeps)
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

	wantEdges := []DepEdge{
		{From: "a.go", To: "b.go", Symbols: []string{"B", "RunB"}},
		{From: "b.go", To: "c.go", Symbols: []string{"C", "RunC"}},
	}
	if !reflect.DeepEqual(pkg.Edges, wantEdges) {
		t.Errorf("Edges = %+v, want %+v", pkg.Edges, wantEdges)
	}

	gotStructNames := make([]string, len(pkg.Structs))
	for i, s := range pkg.Structs {
		gotStructNames[i] = s.Name
	}
	wantStructNames := []string{"A", "B", "C"}
	if !reflect.DeepEqual(gotStructNames, wantStructNames) {
		t.Errorf("Struct names = %v, want %v", gotStructNames, wantStructNames)
	}

	if findStruct(t, pkg, "A").InDiff {
		t.Errorf("expected A.InDiff=false")
	}
	if !findStruct(t, pkg, "B").InDiff {
		t.Errorf("expected B.InDiff=true")
	}
	if findStruct(t, pkg, "C").InDiff {
		t.Errorf("expected C.InDiff=false")
	}

	wantCompositions := []StructRel{
		{From: "A", To: "B"},
		{From: "B", To: "C"},
	}
	if !reflect.DeepEqual(pkg.Compositions, wantCompositions) {
		t.Errorf("Compositions = %+v, want %+v", pkg.Compositions, wantCompositions)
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
	})

	report, err := GenerateScopedReport(dir, []string{"app/b.go"})
	if err != nil {
		t.Fatalf("GenerateScopedReport failed: %v", err)
	}
	if len(report.Packages) != 1 {
		t.Fatalf("expected 1 package, got %d", len(report.Packages))
	}
	pkg := report.Packages[0]

	b := findStruct(t, pkg, "B")
	if b.File != "b.go" || b.Path != "app/b.go" || !b.InDiff {
		t.Errorf("unexpected B struct: %+v", b)
	}
	c := findStruct(t, pkg, "C")
	if c.File != "c.go" || c.Path != "app/c.go" || c.InDiff {
		t.Errorf("unexpected C struct: %+v", c)
	}
	if len(pkg.Structs) != 2 {
		t.Errorf("expected only B and C in structs, got %+v", pkg.Structs)
	}

	wantCMethods := []StructMethod{
		{Exported: true, Name: "Kept", Params: "", Returns: ""},
		{Exported: true, Name: "ToOutOfScope", Params: "", Returns: "D"},
	}
	if !reflect.DeepEqual(c.Methods, wantCMethods) {
		t.Errorf("C.Methods = %+v, want %+v (OmittedMethod from d.go must be excluded)", c.Methods, wantCMethods)
	}

	wantCompositions := []StructRel{
		{From: "B", To: "C"},
	}
	if !reflect.DeepEqual(pkg.Compositions, wantCompositions) {
		t.Errorf("Compositions = %+v, want %+v", pkg.Compositions, wantCompositions)
	}
	if len(pkg.Dependencies) != 0 {
		t.Errorf("Dependencies = %+v, want empty (refs to out-of-scope D omitted)", pkg.Dependencies)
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
	wantEdges := []DepEdge{
		{From: "a.go", To: "b.go", Symbols: []string{"B"}},
	}
	if !reflect.DeepEqual(pkg.Edges, wantEdges) {
		t.Errorf("Edges = %+v, want %+v", pkg.Edges, wantEdges)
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
		{name: "only deleted nonexistent go file", input: `["deleted.go",".github/scripts/go-diagrams/render.go"]`},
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

	t.Run("unfiltered report includes transcribe full graph and cycles", func(t *testing.T) {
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

		wantEdges := []DepEdge{
			{From: "cache.go", To: "pipeline.go", Symbols: []string{"Result", "Segment"}},
			{From: "main.go", To: "pipeline.go", Symbols: []string{"Config", "ExecDeps", "TimeRange", "Transcribe"}},
			{From: "main.go", To: "timecode.go", Symbols: []string{"ParseTimestamp"}},
			{From: "pipeline.go", To: "cache.go", Symbols: []string{"CacheKeyInput", "ComputeCacheKey", "FileCache"}},
			{From: "pipeline.go", To: "timecode.go", Symbols: []string{"RoundSeconds"}},
		}
		if !reflect.DeepEqual(transcribe.Edges, wantEdges) {
			t.Errorf("Edges = %+v, want %+v", transcribe.Edges, wantEdges)
		}

		wantCompositions := []StructRel{
			{From: "Config", To: "TimeRange"},
			{From: "Result", To: "Segment"},
			{From: "whisperItem", To: "whisperOffsets"},
			{From: "whisperOutput", To: "whisperItem"},
		}
		if !reflect.DeepEqual(transcribe.Compositions, wantCompositions) {
			t.Errorf("Compositions = %+v, want %+v", transcribe.Compositions, wantCompositions)
		}

		wantDeps := []StructDep{
			{From: "FileCache", To: "Result", Labels: []string{"Load", "Save"}},
		}
		if !reflect.DeepEqual(transcribe.Dependencies, wantDeps) {
			t.Errorf("Dependencies = %+v, want %+v", transcribe.Dependencies, wantDeps)
		}
	})

	t.Run("scoped report on transcribe/main.go excludes cache.go and breaks cycle", func(t *testing.T) {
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

		for _, s := range pkg.Structs {
			if s.File == "cache.go" {
				t.Errorf("unexpected cache.go struct in scoped report: %+v", s)
			}
		}
	})

	t.Run("scoped report on .github/scripts/go-diagrams/main.go discovers dot-dir module and excludes transcribe", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		input := `[".github/scripts/go-diagrams/main.go"]`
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
			{Label: "analyze.go", Path: ".github/scripts/go-diagrams/analyze.go", InDiff: false},
			{Label: "main.go", Path: ".github/scripts/go-diagrams/main.go", InDiff: true},
			{Label: "scope.go", Path: ".github/scripts/go-diagrams/scope.go", InDiff: false},
		}
		if !reflect.DeepEqual(pkg.Files, wantFiles) {
			t.Errorf("Files = %+v, want %+v", pkg.Files, wantFiles)
		}
		if len(pkg.Cycles) != 0 {
			t.Errorf("expected go-diagrams package to be acyclic, got cycles %v", pkg.Cycles)
		}
	})
}
