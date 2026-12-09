package main

import (
	"bytes"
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
		data, readErr := io.ReadAll(stdin)
		if readErr != nil {
			_, _ = fmt.Fprintf(stderr, "error: read stdin: %v\n", readErr)
			return 1
		}
		var changed []string
		if unmarshalErr := json.Unmarshal(data, &changed); unmarshalErr != nil {
			_, _ = fmt.Fprintf(stderr, "error: parse changed files JSON: %v\n", unmarshalErr)
			return 1
		}
		if changed == nil {
			_, _ = fmt.Fprintf(stderr, "error: parse changed files JSON: expected JSON array\n")
			return 1
		}
		report, err = GenerateScopedReport(*root, changed)
	} else {
		report, err = GenerateReport(*root)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(report); err != nil {
		_, _ = fmt.Fprintf(stderr, "error: marshal report: %v\n", err)
		return 1
	}
	if _, err := stdout.Write(buf.Bytes()); err != nil {
		_, _ = fmt.Fprintf(stderr, "error: write output: %v\n", err)
		return 1
	}
	return 0
}
