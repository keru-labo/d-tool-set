package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func runCLI(args []string, stdin string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	return run(args, strings.NewReader(stdin), &stdout, &stderr), stdout.String(), stderr.String()
}

func mustRunCLI(t *testing.T, args []string, stdin string) string {
	t.Helper()
	code, stdout, stderr := runCLI(args, stdin)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d (stderr: %s)", code, stderr)
	}
	return stdout
}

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

func mustGenerateReport(t *testing.T, files map[string]string) RepoReport {
	t.Helper()
	dir := t.TempDir()
	writeFiles(t, dir, files)
	report, err := GenerateReport(dir)
	if err != nil {
		t.Fatalf("GenerateReport failed: %v", err)
	}
	return report
}

func mustGenerateScopedReport(t *testing.T, files map[string]string, changed []string) RepoReport {
	t.Helper()
	dir := t.TempDir()
	writeFiles(t, dir, files)
	report, err := GenerateScopedReport(dir, changed)
	if err != nil {
		t.Fatalf("GenerateScopedReport failed: %v", err)
	}
	return report
}

func assertContainsAll(t *testing.T, label, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("%s missing %q:\n%s", label, want, got)
		}
	}
}

func assertContainsNone(t *testing.T, label, got string, unwanted ...string) {
	t.Helper()
	for _, bad := range unwanted {
		if strings.Contains(got, bad) {
			t.Errorf("%s unexpectedly contains %q:\n%s", label, bad, got)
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
		if strings.Contains(line, "~~") || strings.Count(line, "~")%2 != 0 {
			t.Errorf("invalid tilde syntax %q in:\n%s", line, diagram)
		}
	}
}

func TestClassDiagramAndMermaidTypeFormatting(t *testing.T) {
	report := mustGenerateReport(t, map[string]string{
		"go.mod": "module example.com/structs\n\ngo 1.22\n",
		"types.go": `package sample

type Box[T any] struct { Value T }
type Pair[K comparable, V any] struct { Key K; Val V }
type Base struct { id int }
type Item struct { Name string }
type Event struct { Code int }
type Payload struct { Raw [4]byte }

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

func (c Container) Count() int { return c.count }
func (c *Container) Reset() {}
`,
		"methods.go": `package sample

func (c *Container) Emit(e Event) (Payload, bool, error) { return Payload{}, false, nil }
func (c *Container) Clone() *Container { return c }
`,
	})
	if len(report.Packages) != 1 || report.Packages[0].Dir != "." {
		t.Fatalf("unexpected packages: %+v", report.Packages)
	}
	pkg := report.Packages[0]

	wantDepGraph := "graph LR\n    f0[\"methods.go\"]\n    f1[\"types.go\"]\n    f0 -->|\"Container, Event, Payload\"| f1"
	if pkg.DepGraph != wantDepGraph {
		t.Errorf("DepGraph =\n%s\nwant:\n%s", pkg.DepGraph, wantDepGraph)
	}

	assertBalancedTildes(t, pkg.ClassDiagram)
	assertContainsAll(t, "ClassDiagram", pkg.ClassDiagram,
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
	)
}

func TestNestedGenericsAvoidNestedTildes(t *testing.T) {
	report := mustGenerateReport(t, map[string]string{
		"go.mod": "module example.com/nested\n\ngo 1.22\n",
		"nested.go": `package nested

type Box[T any] struct { Val T }
type Pair[K any, V any] struct { K K; V V }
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
	cd := report.Packages[0].ClassDiagram
	assertBalancedTildes(t, cd)
	assertContainsAll(t, "ClassDiagram", cd,
		"        +map~string, map[int]struct~ NestedMap",
		"        +map~string, map[int]string[]~ MapOfSlices",
		"        +map~string, chan int~ MapOfChan",
		"        +chan~map[string]int~ ChanOfMap",
		"        +Box~map[string]int~ BoxOfMap",
		"        +Pair~Box[int], map[string]chan bool~ PairOfNested",
		"        +map~string, struct~[] SliceOfMaps",
	)
}

func TestRenderDepGraphEmptyEdgeSymbolsAndEscaping(t *testing.T) {
	files := []depFile{
		{label: `a"1.go`, inDiff: true},
		{label: `b<2>.go`, inDiff: false},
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
	assertContainsNone(t, "unfiltered DepGraph", renderDepGraph(files, edges, false), "[影響]")
}

func TestNestedModuleAndStandaloneDirectoryGrouping(t *testing.T) {
	report := mustGenerateReport(t, map[string]string{
		"modA/go.mod":        "module example.com/a\n\ngo 1.22\n",
		"modA/a.go":          "package a\n\nfunc A() {}\n",
		"modA/submod/go.mod": "module example.com/sub\n\ngo 1.22\n",
		"modA/submod/s.go":   "package sub\n\nfunc S() {}\n",
		"standalone/solo.go": "package solo\n\nfunc Solo() {}\n",
	})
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

	stdout := mustRunCLI(t, []string{"-root", dir}, "")
	assertNoNullJSON(t, stdout)
	assertContainsAll(t, "CLI JSON", stdout, `"cycles":[]`)

	var raw struct {
		Packages []map[string]any `json:"packages"`
	}
	if err := json.Unmarshal([]byte(stdout), &raw); err != nil {
		t.Fatalf("unmarshal raw JSON: %v", err)
	}
	if len(raw.Packages) != 1 {
		t.Fatalf("expected 1 package, got %d", len(raw.Packages))
	}
	keys := make([]string, 0, len(raw.Packages[0]))
	for k := range raw.Packages[0] {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	if !reflect.DeepEqual(keys, []string{"classDiagram", "cycles", "depGraph", "dir"}) {
		t.Errorf("package JSON keys = %v", keys)
	}

	var report RepoReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if pkg := report.Packages[0]; pkg.ClassDiagram != "" || len(pkg.Cycles) != 0 {
		t.Errorf("expected empty classDiagram/cycles, got %+v", pkg)
	}
}

func TestEmptyStructRendersCompactClassLine(t *testing.T) {
	report := mustGenerateReport(t, map[string]string{
		"go.mod":  "module example.com/empty\n\ngo 1.22\n",
		"main.go": "package main\n\ntype Marker struct{}\n",
	})
	if got, want := report.Packages[0].ClassDiagram, "classDiagram\n    class Marker"; got != want {
		t.Errorf("ClassDiagram =\n%s\nwant:\n%s", got, want)
	}
}

func TestSamePackageDepsAndShadowingImmunity(t *testing.T) {
	report := mustGenerateReport(t, map[string]string{
		"go.mod": "module example.com/shadow\n\ngo 1.22\n",
		"symbols.go": `package shadow

const (
	LocalVar = 1; ParamSym = 2; ResultSym = 3; RangeSym = 4
	SwitchSym = 5; FieldSym = 6; LabelSym = 7
	RealRef1 = 8; RealRef2 = 9; RealRef3 = 10
	RealRef4 = 11; RealRef5 = 12; RealRef6 = 13
)

func fmt() {}
`,
		"shadowed.go": `package shadow

import "fmt"

type Holder struct { FieldSym int }

func onlyShadowed(ParamSym int, items []int, x any) (ResultSym int) {
	LocalVar := 42
	_, _, ResultSym = LocalVar, ParamSym, 1
	for RangeSym := range items { _ = RangeSym }
	switch SwitchSym := x.(type) {
	case int:
		_ = SwitchSym
	}
	h := Holder{FieldSym: 10}
	_ = h.FieldSym
LabelSym:
	for i := 0; i < 1; i++ { break LabelSym }
	_, _ = fmt.Println("stdlib import shadows package symbol")
	return ResultSym
}
`,
		"caller.go": "package shadow\n\nfunc useMany() int { return RealRef1 + RealRef2 + RealRef3 + RealRef4 + RealRef5 + RealRef6 }\n",
	})
	want := strings.Join([]string{
		`graph LR`,
		`    f0["caller.go"]`,
		`    f1["shadowed.go"]`,
		`    f2["symbols.go"]`,
		`    f0 -->|"RealRef1, RealRef2, RealRef3, RealRef4, ... (+2)"| f2`,
	}, "\n")
	if got := report.Packages[0].DepGraph; got != want {
		t.Errorf("DepGraph =\n%s\nwant:\n%s", got, want)
	}
}

func TestCrossPackageModuleDependencies(t *testing.T) {
	report := mustGenerateReport(t, map[string]string{
		"go.mod": "module example.com/app\n\ngo 1.22\n",
		"cmd/main.go": `package main

import (
	"fmt"
	_ "example.com/app/pkg/boot"
	. "example.com/app/pkg/dotpkg"
	st "example.com/app/pkg/store"
)

type App struct { DB *st.Store }
func (a *App) Load() st.Record { fmt.Println(DotValue); return st.NewRecord() }
`,
		"pkg/boot/a.go":        "package boot\n\nfunc init() {}\n",
		"pkg/boot/b.go":        "package boot\n\nvar unused = 1\n",
		"pkg/dotpkg/dot.go":    "package dotpkg\n\nconst DotValue = \"ok\"\n",
		"pkg/store/factory.go": "package store\n\nfunc NewRecord() Record { return Record{} }\n",
		"pkg/store/store.go":   "package store\n\ntype Store struct { DSN string }\ntype Record struct { ID string }\n",
	})
	if len(report.Packages) != 1 {
		t.Fatalf("expected 1 grouped module report, got %d", len(report.Packages))
	}
	pkg := report.Packages[0]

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
	assertContainsAll(t, "ClassDiagram", pkg.ClassDiagram,
		"    class main_App {",
		"    class store_Store {",
		"    class store_Record {",
		"    main_App *-- store_Store",
		"    main_App ..> store_Record : Load",
	)
}

func TestCycleDetection(t *testing.T) {
	t.Run("two-file cycle", func(t *testing.T) {
		report := mustGenerateReport(t, map[string]string{
			"go.mod": "module example.com/c2\n\ngo 1.22\n",
			"b.go":   "package c2\n\nfunc B() { A() }\n",
			"a.go":   "package c2\n\nfunc A() { B() }\n",
		})
		if want := [][]string{{"a.go", "b.go"}}; !reflect.DeepEqual(report.Packages[0].Cycles, want) {
			t.Errorf("got cycles %v, want %v", report.Packages[0].Cycles, want)
		}
	})

	t.Run("three-file cycle rotated to smallest label", func(t *testing.T) {
		report := mustGenerateReport(t, map[string]string{
			"go.mod": "module example.com/c3\n\ngo 1.22\n",
			"c.go":   "package c3\n\nfunc C() { A() }\n",
			"a.go":   "package c3\n\nfunc A() { B() }\n",
			"b.go":   "package c3\n\nfunc B() { C() }\n",
		})
		if want := [][]string{{"a.go", "b.go", "c.go"}}; !reflect.DeepEqual(report.Packages[0].Cycles, want) {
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
		stdout := mustRunCLI(t, []string{"-root", dir}, "")
		assertContainsAll(t, "CLI JSON", stdout, `"cycles":[]`)
		assertNoNullJSON(t, stdout)
	})
}

func TestScopedOneHopChainAndStructFiltering(t *testing.T) {
	files := map[string]string{
		"pkg/go.mod": "module example.com/chain\n\ngo 1.22\n",
		"pkg/a.go":   "package chain\n\ntype A struct { B B }\nfunc RunA() { RunB() }\n",
		"pkg/b.go":   "package chain\n\ntype B struct { C C }\ntype BExtra struct { X int }\nfunc (b *B) Do(a Arg) Ret { return Ret{} }\nfunc RunB() { RunC() }\n",
		"pkg/c.go":   "package chain\n\ntype C struct { D D }\ntype CHelper struct { V int }\ntype Arg struct { R Ret }\ntype Ret struct { OK bool }\nfunc (c *C) ToOutOfScope() D { return D{} }\nfunc RunC() { RunD() }\n",
		"pkg/d.go":   "package chain\n\ntype D struct { Val int }\nfunc RunD() {}\n",
	}
	report := mustGenerateScopedReport(t, files, []string{"./pkg\\b.go"})

	if len(report.Packages) != 1 || report.Packages[0].Dir != "pkg" {
		t.Fatalf("unexpected packages: %+v", report.Packages)
	}
	pkg := report.Packages[0]

	wantDepGraph := strings.Join([]string{
		`graph LR`,
		`    f0["a.go [影響]"]`,
		`    f1["b.go"]`,
		`    f2["c.go [影響]"]`,
		`    f0 -->|"B, RunB"| f1`,
		`    f1 -->|"Arg, C, Ret, RunC"| f2`,
	}, "\n")
	if pkg.DepGraph != wantDepGraph {
		t.Errorf("DepGraph =\n%s\nwant:\n%s", pkg.DepGraph, wantDepGraph)
	}
	assertContainsAll(t, "ClassDiagram", pkg.ClassDiagram,
		"class B {", "class BExtra {", "class C {", "class Arg {", "class Ret {",
		"B *-- C", "Arg *-- Ret", "B ..> Arg : Do", "B ..> Ret : Do",
	)
	assertContainsNone(t, "ClassDiagram", pkg.ClassDiagram,
		"class A {", "class CHelper", "class D", "A *-- B", "C *-- D", "C ..> D",
	)

	files["pkg/e.go"] = "package chain\n\nfunc OnlyFunc() { RunB() }\n"
	noStruct := mustGenerateScopedReport(t, files, []string{"pkg/e.go"}).Packages[0]
	assertContainsAll(t, "DepGraph", noStruct.DepGraph, `["e.go"]`, `["b.go [影響]"]`)
	if noStruct.ClassDiagram != "" {
		t.Errorf("expected empty ClassDiagram, got:\n%s", noStruct.ClassDiagram)
	}
}

func TestScopedStructSameNameAcrossPackages(t *testing.T) {
	files := map[string]string{
		"go.mod": "module example.com/dup\n\ngo 1.22\n",
		"root.go": `package app

import sub "example.com/dup/app"

type Item struct {
	Sub     sub.Item
	RootDep RootDep
}
type RootDep struct { V int }
`,
		"app/item.go":  "package app\n\ntype Item struct { SubDep SubDep }\ntype SubDep struct { V int }\n",
		"other/ext.go": "package other\n\ntype Extra struct { V int }\n",
	}

	subOnly := mustGenerateScopedReport(t, files, []string{"app/item.go"}).Packages[0].ClassDiagram
	assertContainsAll(t, "subOnly ClassDiagram", subOnly,
		"class app_Item_2 {", "class app_SubDep {", "app_Item_2 *-- app_SubDep",
	)
	assertContainsNone(t, "subOnly ClassDiagram", subOnly,
		"class app_Item {", "class app_RootDep", "class other_Extra", "app_Item *--",
	)

	rootOnly := mustGenerateScopedReport(t, files, []string{"root.go"}).Packages[0].ClassDiagram
	assertContainsAll(t, "rootOnly ClassDiagram", rootOnly,
		"class app_Item {", "class app_Item_2 {", "class app_RootDep {",
		"app_Item *-- app_Item_2", "app_Item *-- app_RootDep",
	)
	assertContainsNone(t, "rootOnly ClassDiagram", rootOnly,
		"class app_SubDep", "class other_Extra", "app_Item_2 *-- app_SubDep",
	)
}

func TestScopedStructGenericTypeParamShadowing(t *testing.T) {
	files := map[string]string{
		"go.mod":   "module example.com/gen\n\ngo 1.22\n",
		"types.go": "package gen\n\ntype Item struct { ID int }\ntype Shadow struct { X int }\ntype Real struct { OK bool }\ntype Keep struct { V int }\n",
		"box.go": `package gen

type Box[Item any] struct {
	Val Item
	Fn  func(Item) Real
}

func (b *Box[Shadow]) Use(s Shadow) Real { return Real{} }
`,
		"holder.go": `package gen

type Holder[Keep any] struct { Val Keep }

func (h *Holder[T]) Use(k Keep) T { return h.Val }
`,
	}

	boxCD := mustGenerateScopedReport(t, files, []string{"box.go"}).Packages[0].ClassDiagram
	assertContainsAll(t, "box ClassDiagram", boxCD, "class Box {", "class Real {", "Box ..> Real : Fn, Use")
	assertContainsNone(t, "box ClassDiagram", boxCD, "class Item", "class Shadow", "Box *-- Item", "Box ..> Item", "Box ..> Shadow")

	holderCD := mustGenerateScopedReport(t, files, []string{"holder.go"}).Packages[0].ClassDiagram
	assertContainsAll(t, "holder ClassDiagram", holderCD, "class Holder {", "class Keep {", "Holder ..> Keep : Use")
	assertContainsNone(t, "holder ClassDiagram", holderCD, "Holder *-- Keep")
}

func TestScopedStructEmbeddedFuncRefAndMethodAndWrappers(t *testing.T) {
	files := map[string]string{
		"go.mod":        "module example.com/refs\n\ngo 1.22\n",
		"seed.go":       "package refs\n\ntype Seed struct {\n\tBox[func(Payload) error]\n\tP *PtrT\n\tS []SliceT\n\tM map[MapK]MapV\n\tF func(FnArg) FnRet\n}\n",
		"seed_extra.go": "package refs\n\nfunc (s *Seed) Call(a MethodArg) MethodRet { return MethodRet{} }\n",
		"targets.go":    "package refs\n\ntype Box[T any] struct { Val T }\ntype Payload struct { Raw int }\ntype PtrT struct { V int }\ntype SliceT struct { V int }\ntype MapK struct { V int }\ntype MapV struct { V int }\ntype FnArg struct { V int }\ntype FnRet struct { V int }\ntype MethodArg struct { V int }\ntype MethodRet struct { V int }\ntype Unref struct { V int }\n",
	}

	cd := mustGenerateScopedReport(t, files, []string{"seed.go"}).Packages[0].ClassDiagram
	assertContainsAll(t, "ClassDiagram", cd,
		"class Seed {", "class Box {", "class Payload {",
		"class PtrT {", "class SliceT {", "class MapK {", "class MapV {",
		"class FnArg {", "class FnRet {", "class MethodArg {", "class MethodRet {",
		"Seed *-- Box", "Seed ..> Payload : Box",
		"Seed *-- PtrT", "Seed *-- SliceT", "Seed *-- MapK", "Seed *-- MapV",
		"Seed ..> FnArg : F", "Seed ..> FnRet : F",
		"Seed ..> MethodArg : Call", "Seed ..> MethodRet : Call",
	)
	assertContainsNone(t, "ClassDiagram", cd, "class Unref")
}

func TestScopedCycleDetection(t *testing.T) {
	t.Run("cycle inside scope is reported", func(t *testing.T) {
		report := mustGenerateScopedReport(t, map[string]string{
			"go.mod": "module example.com/sc1\n\ngo 1.22\n",
			"a.go":   "package sc1\n\nfunc A() { B() }\n",
			"b.go":   "package sc1\n\nfunc B() { A() }\n",
			"z.go":   "package sc1\n\nfunc Z() {}\n",
		}, []string{"a.go"})
		if want := [][]string{{"a.go", "b.go"}}; !reflect.DeepEqual(report.Packages[0].Cycles, want) {
			t.Errorf("Cycles = %v, want %v", report.Packages[0].Cycles, want)
		}
	})

	t.Run("cycle outside scope is omitted", func(t *testing.T) {
		report := mustGenerateScopedReport(t, map[string]string{
			"go.mod": "module example.com/sc2\n\ngo 1.22\n",
			"a.go":   "package sc2\n\nfunc A() { B() }\n",
			"b.go":   "package sc2\n\nfunc B() { C() }\n",
			"c.go":   "package sc2\n\nfunc C() { D() }\n",
			"d.go":   "package sc2\n\nfunc D() { C() }\n",
		}, []string{"a.go"})
		if len(report.Packages[0].Cycles) != 0 {
			t.Errorf("expected no cycles in scope, got %v", report.Packages[0].Cycles)
		}
	})

	t.Run("cycle broken by excluding 2-hop node is omitted", func(t *testing.T) {
		report := mustGenerateScopedReport(t, map[string]string{
			"go.mod": "module example.com/sc3\n\ngo 1.22\n",
			"a.go":   "package sc3\n\nfunc A() { B() }\n",
			"b.go":   "package sc3\n\nfunc B() { C() }\n",
			"c.go":   "package sc3\n\nfunc C() { D() }\n",
			"d.go":   "package sc3\n\nfunc D() { A() }\n",
		}, []string{"a.go"})
		pkg := report.Packages[0]
		wantDepGraph := strings.Join([]string{
			`graph LR`,
			`    f0["a.go"]`,
			`    f1["b.go [影響]"]`,
			`    f2["d.go [影響]"]`,
			`    f0 -->|"B"| f1`,
			`    f2 -->|"A"| f0`,
		}, "\n")
		if pkg.DepGraph != wantDepGraph || len(pkg.Cycles) != 0 {
			t.Errorf("unexpected scoped broken cycle: DepGraph=\n%s\nCycles=%v", pkg.DepGraph, pkg.Cycles)
		}
	})
}

func TestScopedDotDirAndIgnoredDirs(t *testing.T) {
	report := mustGenerateScopedReport(t, map[string]string{
		".github/tool/go.mod": "module example.com/gh\n\ngo 1.22\n",
		".github/tool/a.go":   "package tool\n\nfunc A() { B() }\n",
		".github/tool/b.go":   "package tool\n\nfunc B() {}\n",
		".github/tool/c.go":   "package tool\n\nfunc C() {}\n",
		".hidden/secret.go":   "package hidden\n\nfunc S() {}\n",
		"vendor/dep/dep.go":   "package dep\n\nfunc Dep() {}\n",
		"testdata/fix.go":     "package fix\n\nfunc Fix() {}\n",
		"node_modules/x/x.go": "package x\n\nfunc X() {}\n",
		".git/hooks/h.go":     "package hooks\n\nfunc H() {}\n",
	}, []string{
		".github/tool/a.go",
		"vendor/dep/dep.go",
		"testdata/fix.go",
		"node_modules/x/x.go",
		".git/hooks/h.go",
		"../outside.go",
	})
	if len(report.Packages) != 1 || report.Packages[0].Dir != ".github/tool" {
		t.Fatalf("expected 1 package (.github/tool), got %+v", report.Packages)
	}
	wantDepGraph := "graph LR\n    f0[\"a.go\"]\n    f1[\"b.go [影響]\"]\n    f0 -->|\"B\"| f1"
	if got := report.Packages[0].DepGraph; got != wantDepGraph {
		t.Errorf("DepGraph =\n%s\nwant:\n%s", got, wantDepGraph)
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
			if stdout := mustRunCLI(t, []string{"-root", dir, "-changed-stdin"}, tc.input); stdout != "{\"packages\":[]}\n" {
				t.Errorf("stdout = %q, want {\"packages\":[]}\\n", stdout)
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
	if stdout := mustRunCLI(t, []string{"-root", dir}, ""); stdout != "{\"packages\":[]}\n" {
		t.Errorf("expected {\"packages\":[]}\\n, got %q", stdout)
	}
}

func TestCLIErrorOnInvalidRoot(t *testing.T) {
	code, _, stderr := runCLI([]string{"-root", filepath.Join(t.TempDir(), "does-not-exist")}, "")
	if code == 0 || stderr == "" {
		t.Fatalf("expected non-zero exit and stderr, got code=%d stderr=%q", code, stderr)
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
			code, stdout, stderr := runCLI([]string{"-root", dir, "-changed-stdin"}, tc.input)
			if code != 1 || stderr == "" {
				t.Fatalf("expected exit 1 with stderr, got code=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
		})
	}
}

func TestRealRepoSmoke(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	if _, err := os.Stat(filepath.Join(repoRoot, "plugins", "d-tool-set", "tools", "transcribe")); err != nil {
		t.Skipf("transcribe package not found: %v", err)
	}

	t.Run("unfiltered report includes acyclic transcribe full Mermaid graphs", func(t *testing.T) {
		stdout := mustRunCLI(t, []string{"-root", repoRoot}, "")
		if !strings.HasSuffix(stdout, "\n") {
			t.Errorf("expected trailing newline in CLI JSON output")
		}
		assertNoNullJSON(t, stdout)

		var report RepoReport
		if err := json.Unmarshal([]byte(stdout), &report); err != nil {
			t.Fatalf("unmarshal CLI JSON: %v", err)
		}
		idx := slices.IndexFunc(report.Packages, func(p PackageReport) bool {
			return p.Dir == "plugins/d-tool-set/tools/transcribe"
		})
		if idx < 0 {
			t.Fatalf("transcribe package not found in report: %+v", report.Packages)
		}
		pkg := report.Packages[idx]
		if len(pkg.Cycles) != 0 {
			t.Errorf("got cycles %v, want empty", pkg.Cycles)
		}
		assertContainsNone(t, "unfiltered DepGraph", pkg.DepGraph, "[影響]")
		assertContainsAll(t, "DepGraph", pkg.DepGraph, "graph LR", `["cache.go"]`, `["timecode.go"]`)
		assertBalancedTildes(t, pkg.ClassDiagram)
		assertContainsAll(t, "ClassDiagram", pkg.ClassDiagram,
			"classDiagram", "class FileCache",
			"+Load(key string) byte[], bool, error",
			"+Save(key string, data byte[]) error",
		)
	})

	t.Run("scoped report on transcribe/cache.go includes cache.go and FileCache and excludes timecode.go", func(t *testing.T) {
		report, err := GenerateScopedReport(repoRoot, []string{"plugins/d-tool-set/tools/transcribe/cache.go"})
		if err != nil {
			t.Fatalf("GenerateScopedReport failed: %v", err)
		}
		if len(report.Packages) != 1 || report.Packages[0].Dir != "plugins/d-tool-set/tools/transcribe" {
			t.Fatalf("unexpected packages: %+v", report.Packages)
		}
		pkg := report.Packages[0]
		if len(pkg.Cycles) != 0 {
			t.Errorf("Cycles = %v, want empty", pkg.Cycles)
		}
		assertContainsAll(t, "scoped DepGraph", pkg.DepGraph, `["cache.go"]`)
		assertContainsNone(t, "scoped DepGraph", pkg.DepGraph, `cache.go [影響]`, "timecode.go")
		assertBalancedTildes(t, pkg.ClassDiagram)
		assertContainsAll(t, "scoped ClassDiagram", pkg.ClassDiagram, "class FileCache")
	})

	t.Run("scoped report on .github/scripts/go-diagrams produces valid Mermaid without nested tildes", func(t *testing.T) {
		input := `[".github/scripts/go-diagrams/main.go",".github/scripts/go-diagrams/analyze.go"]`
		stdout := mustRunCLI(t, []string{"-root", repoRoot, "-changed-stdin"}, input)
		assertNoNullJSON(t, stdout)

		var report RepoReport
		if err := json.Unmarshal([]byte(stdout), &report); err != nil {
			t.Fatalf("unmarshal CLI JSON: %v", err)
		}
		if len(report.Packages) != 1 || report.Packages[0].Dir != ".github/scripts/go-diagrams" {
			t.Fatalf("unexpected packages: %+v", report.Packages)
		}
		pkg := report.Packages[0]
		assertContainsAll(t, "scoped DepGraph", pkg.DepGraph,
			`f0["analyze.go"]`, `f1["main.go"]`, `f2["render.go [影響]"]`, `f3["scope.go [影響]"]`,
		)
		assertBalancedTildes(t, pkg.ClassDiagram)
		assertContainsAll(t, "ClassDiagram", pkg.ClassDiagram, "map~edgeKey, map[string]struct~ edgeSyms")
		if want := [][]string{{"analyze.go", "render.go"}}; !reflect.DeepEqual(pkg.Cycles, want) {
			t.Errorf("Cycles = %v, want %v", pkg.Cycles, want)
		}
	})
}

func TestBrokenGoFilesAreSkippedWithoutAbortingReport(t *testing.T) {
	files := map[string]string{
		"go.mod":    "module example.com/broken\n\ngo 1.22\n",
		"good.go":   "package broken\n\ntype Good struct { ID int }\nfunc Run() {}\n",
		"broken.go": "package broken\n\nfunc Broken( {\n",
	}

	t.Run("broken file outside diff still generates diagrams for valid diff", func(t *testing.T) {
		report := mustGenerateScopedReport(t, files, []string{"good.go"})
		if len(report.Packages) != 1 {
			t.Fatalf("unexpected packages: %+v", report.Packages)
		}
		pkg := report.Packages[0]
		assertContainsAll(t, "DepGraph", pkg.DepGraph, `["good.go"]`)
		assertContainsAll(t, "ClassDiagram", pkg.ClassDiagram, "class Good {")
		if want := []string{"broken.go"}; !reflect.DeepEqual(pkg.SkippedFiles, want) {
			t.Errorf("SkippedFiles = %v, want %v", pkg.SkippedFiles, want)
		}
	})

	t.Run("broken WIP file in diff degrades to empty diagrams with skippedFiles", func(t *testing.T) {
		report := mustGenerateScopedReport(t, files, []string{"broken.go"})
		if len(report.Packages) != 1 {
			t.Fatalf("unexpected packages: %+v", report.Packages)
		}
		pkg := report.Packages[0]
		if pkg.DepGraph != "" || pkg.ClassDiagram != "" || len(pkg.Cycles) != 0 {
			t.Errorf("expected empty diagrams, got %+v", pkg)
		}
		if want := []string{"broken.go"}; !reflect.DeepEqual(pkg.SkippedFiles, want) {
			t.Errorf("SkippedFiles = %v, want %v", pkg.SkippedFiles, want)
		}
	})
}
