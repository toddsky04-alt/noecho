package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIDemoAndAudit(t *testing.T) {
	var out, errBuf bytes.Buffer
	if code := runCLI([]string{"demo"}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("demo exited %d: %s", code, errBuf.String())
	}
	for _, want := range []string{"FIXED (-2):", "NEW (+1):", "OSCILLATION DETECTED", "UNCHANGED", "noecho Session Efficiency Ledger"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("demo output missing %q:\n%s", want, out.String())
		}
	}

	out.Reset()
	errBuf.Reset()
	sample := filepath.Join("..", "..", "examples", "sample-session.jsonl")
	if code := runCLI([]string{"audit", sample}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("audit exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "Recoverable loss") {
		t.Fatalf("unexpected audit output:\n%s", out.String())
	}
}
