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

func TestStructClassDiagramAndRelationships(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod": "module example.com/structs\n\ngo 1.22\n",
		"types.go": `package sample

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

	cd := pkg.ClassDiagram
	expectedLines := []string{
		"classDiagram",
		"    class Base {",
		"        -int id",
		"    }",
		"    class Container {",
		"        +*Base Base",
		"        +Item[] Items",
		"        +map~string, *Item~ ByKey",
		"        +chan~Event~ Events",
		"        +any Meta",
		"        +interface Reader",
		"        +struct Inline",
		"        +func OnNotify",
		"        -int count",
		"        +Clone() *Container",
		"        +Count() int",
		"        +Emit(e Event) Payload, bool, error",
		"        +Reset()",
		"    }",
		"        +byte[4] Raw",
		"    Container *-- Base",
		"    Container *-- Event",
		"    Container *-- Item",
		"    Container ..> Event : Emit",
		"    Container ..> Payload : Emit, OnNotify",
	}
	for _, want := range expectedLines {
		if !strings.Contains(cd, want) {
			t.Errorf("classDiagram missing %q\ngot:\n%s", want, cd)
		}
	}

	if strings.Contains(cd, "+Reset() ") {
		t.Errorf("expected no trailing space on void method:\n%s", cd)
	}
	if strings.Contains(cd, "Container ..> Container") {
		t.Errorf("unexpected self-dependency in classDiagram:\n%s", cd)
	}
	if strings.Contains(cd, "Container *-- Payload") {
		t.Errorf("func-typed field should not emit composition:\n%s", cd)
	}
	if !strings.Contains(pkg.DepGraph, `f0 -->|"Container, Event, Payload"| f1`) {
		t.Errorf("expected methods.go -> types.go edge with receiver and signature types, got:\n%s", pkg.DepGraph)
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

func TestNoStructsReturnsEmptyClassDiagram(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod":  "module example.com/nostruct\n\ngo 1.22\n",
		"main.go": "package main\n\nfunc main() {}\n",
	})

	report, err := GenerateReport(dir)
	if err != nil {
		t.Fatalf("GenerateReport failed: %v", err)
	}
	if len(report.Packages) != 1 {
		t.Fatalf("expected 1 package, got %d", len(report.Packages))
	}
	if report.Packages[0].ClassDiagram != "" {
		t.Errorf("expected empty ClassDiagram, got %q", report.Packages[0].ClassDiagram)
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
	dep := report.Packages[0].DepGraph

	if strings.Contains(dep, "f1 -->") {
		t.Errorf("expected shadowed.go (f1) to have no outgoing edges, got:\n%s", dep)
	}
	wantEdge := `f0 -->|"RealRef1, RealRef2, RealRef3, RealRef4, ... (+2)"| f2`
	if !strings.Contains(dep, wantEdge) {
		t.Errorf("expected edge %s, got:\n%s", wantEdge, dep)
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

	expectedNodes := []string{
		`f0["cmd/main.go"]`,
		`f1["pkg/boot/a.go"]`,
		`f2["pkg/boot/b.go"]`,
		`f3["pkg/dotpkg/dot.go"]`,
		`f4["pkg/store/factory.go"]`,
		`f5["pkg/store/store.go"]`,
	}
	for _, node := range expectedNodes {
		if !strings.Contains(pkg.DepGraph, node) {
			t.Errorf("missing node %s in depGraph:\n%s", node, pkg.DepGraph)
		}
	}

	expectedEdges := []string{
		`f0 -->|"import pkg/boot"| f1`,
		`f0 -->|"DotValue"| f3`,
		`f0 -->|"st.NewRecord"| f4`,
		`f0 -->|"st.Record, st.Store"| f5`,
		`f4 -->|"Record"| f5`,
	}
	for _, edge := range expectedEdges {
		if !strings.Contains(pkg.DepGraph, edge) {
			t.Errorf("missing edge %s in depGraph:\n%s", edge, pkg.DepGraph)
		}
	}

	expectedClassLines := []string{
		"    class main_App {",
		"    class store_Record {",
		"    class store_Store {",
		"    main_App *-- store_Store",
		"    main_App ..> store_Record : Load",
	}
	for _, line := range expectedClassLines {
		if !strings.Contains(pkg.ClassDiagram, line) {
			t.Errorf("missing %q in classDiagram:\n%s", line, pkg.ClassDiagram)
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
		code := run([]string{"-root", dir}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("expected exit 0, got %d (stderr: %s)", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), `"cycles":[]`) {
			t.Errorf("expected JSON to contain %q, got: %s", `"cycles":[]`, stdout.String())
		}
	})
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
	code := run([]string{"-root", dir}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d (stderr: %s)", code, stderr.String())
	}
	if stdout.String() != "{\"packages\":[]}\n" {
		t.Errorf("expected {\"packages\":[]}\\n, got %q", stdout.String())
	}
}

func TestCLIErrorOnInvalidRoot(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"-root", filepath.Join(t.TempDir(), "does-not-exist")}, &stdout, &stderr)
	if code == 0 {
		t.Fatalf("expected non-zero exit code for missing root")
	}
	if stderr.Len() == 0 {
		t.Errorf("expected error message on stderr")
	}
}

func TestRealTranscribeRepoSmoke(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	transcribeDir := filepath.Join(repoRoot, "plugins", "d-tool-set", "tools", "transcribe")
	if _, err := os.Stat(transcribeDir); err != nil {
		t.Skipf("transcribe package not found at %s: %v", transcribeDir, err)
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{"-root", repoRoot}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("CLI failed with code %d: %s", code, stderr.String())
	}
	if !strings.HasSuffix(stdout.String(), "\n") {
		t.Errorf("expected trailing newline in CLI JSON output")
	}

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

	for _, want := range []string{
		`f0["cache.go"]`,
		`f1["main.go"]`,
		`f2["pipeline.go"]`,
		`f3["timecode.go"]`,
		`f0 -->|"Result, Segment"| f2`,
		`f1 -->|"Config, ExecDeps, TimeRange, Transcribe"| f2`,
		`f1 -->|"ParseTimestamp"| f3`,
		`f2 -->|"CacheKeyInput, ComputeCacheKey, FileCache"| f0`,
		`f2 -->|"RoundSeconds"| f3`,
	} {
		if !strings.Contains(transcribe.DepGraph, want) {
			t.Errorf("depGraph missing %q\ngot:\n%s", want, transcribe.DepGraph)
		}
	}

	allStructs := []string{
		"CacheKeyInput",
		"Config",
		"ExecDeps",
		"FileCache",
		"Result",
		"Segment",
		"TimeRange",
		"whisperItem",
		"whisperOffsets",
		"whisperOutput",
	}
	for _, s := range allStructs {
		if !strings.Contains(transcribe.ClassDiagram, "class "+s+" {") {
			t.Errorf("classDiagram missing struct %s\ngot:\n%s", s, transcribe.ClassDiagram)
		}
	}

	for _, rel := range []string{
		"Config *-- TimeRange",
		"Result *-- Segment",
		"whisperItem *-- whisperOffsets",
		"whisperOutput *-- whisperItem",
		"FileCache ..> Result : Load, Save",
	} {
		if !strings.Contains(transcribe.ClassDiagram, rel) {
			t.Errorf("classDiagram missing relation %q\ngot:\n%s", rel, transcribe.ClassDiagram)
		}
	}
}
