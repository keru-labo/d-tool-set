package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runCLI(args []string, stdin string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := run(args, strings.NewReader(stdin), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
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

	gotUnfiltered := renderDepGraph(files, edges, false)
	if strings.Contains(gotUnfiltered, "[影響]") {
		t.Errorf("unfiltered DepGraph must not contain [影響]:\n%s", gotUnfiltered)
	}
}
