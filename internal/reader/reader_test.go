package reader

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toddsky04-alt/noecho/internal/store"
)

func TestStatefulDeltaReadAndOutline(t *testing.T) {
	dir := t.TempDir()
	goFile := filepath.Join(dir, "calc.go")

	var lines []string
	lines = append(lines, "package calc", "", "type Engine struct {", "	Rate float64", "}", "")
	for i := 0; i < 40; i++ {
		lines = append(lines, "// filler documentation line for realistic token volume measurement")
	}
	lines = append(lines, "func (e *Engine) Apply(v float64) float64 {", "	return v * e.Rate", "}")
	v1 := strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(goFile, []byte(v1), 0o644); err != nil {
		t.Fatal(err)
	}

	st := &store.SessionState{
		Workspace: dir,
		SessionID: "test",
		Commands:  make(map[string]*store.CommandHistory),
		Files:     make(map[string]*store.FileSnapshot),
		Drill:     make(map[string]store.DrillEntry),
	}

	// 1. Outline mode via Go AST.
	outRes, err := Read(st, goFile, Options{Outline: true})
	if err != nil {
		t.Fatal(err)
	}
	if outRes.Mode != "outline" || !strings.Contains(outRes.Output, "Engine") || !strings.Contains(outRes.Output, "Apply") {
		t.Fatalf("unexpected outline output:\n%s", outRes.Output)
	}

	// 2. First full read.
	r1, err := Read(st, goFile, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r1.Mode != "full" {
		t.Fatalf("expected full, got %s", r1.Mode)
	}

	// 3. Re-read unchanged -> 1-line proof!
	r2, err := Read(st, goFile, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r2.Mode != "unchanged" {
		t.Fatalf("expected unchanged, got %s", r2.Mode)
	}
	if r2.SavedTokens <= 0 {
		t.Fatalf("expected positive token savings on unchanged read, got %d", r2.SavedTokens)
	}

	// 4. Modify 1 line -> delta diff!
	v2 := strings.Replace(v1, "return v * e.Rate", "return v * e.Rate + 1.0", 1)
	if err := os.WriteFile(goFile, []byte(v2), 0o644); err != nil {
		t.Fatal(err)
	}
	r3, err := Read(st, goFile, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r3.Mode != "delta" {
		t.Fatalf("expected delta, got %s\n%s", r3.Mode, r3.Output)
	}
	if !strings.Contains(r3.Output, "+  48 | \treturn v * e.Rate + 1.0") {
		t.Fatalf("expected line-numbered diff in output:\n%s", r3.Output)
	}
}
