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
