package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("go-diagrams", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "repository root directory")
	changedStdin := fs.Bool("changed-stdin", false, "read JSON array of changed repo-relative paths from stdin")
	if err := fs.Parse(args); err != nil {
		return 1
	}

	var (
		report RepoReport
		err    error
	)
	if *changedStdin {
		var changed []string
		if changed, err = readChangedJSON(stdin); err == nil {
			report, err = GenerateScopedReport(*root, changed)
		}
	} else {
		report, err = GenerateReport(*root)
	}
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}

	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(report); err != nil {
		fmt.Fprintf(stderr, "error: marshal report: %v\n", err)
		return 1
	}
	return 0
}

func readChangedJSON(r io.Reader) ([]string, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("read stdin: %w", err)
	}
	var changed []string
	if err := json.Unmarshal(data, &changed); err != nil {
		return nil, fmt.Errorf("parse changed files JSON: %w", err)
	}
	if changed == nil {
		return nil, fmt.Errorf("parse changed files JSON: expected JSON array")
	}
	return changed, nil
}
