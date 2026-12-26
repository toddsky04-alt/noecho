package delta

import (
	"strings"
	"testing"

	"github.com/toddsky04-alt/noecho/internal/store"
)

func TestComputeDeltaAndRender(t *testing.T) {
	prev := &store.RunSnapshot{
		RunNumber: 1,
		Items: []store.DiagnosticItem{
			{ID: "r1-e1", Key: "pytest::t1", Summary: "t1 — boom", Body: "line1\nAssertionError: 1==2", ContentHash: "h1"},
			{ID: "r1-e2", Key: "pytest::t2", Summary: "t2 — nil", Body: "line1\nTypeError: nil", ContentHash: "h2"},
			{ID: "r1-e3", Key: "pytest::t3", Summary: "t3 — old", Body: "expected 1\ngot 2", ContentHash: "h3"},
		},
	}
	cur := []store.DiagnosticItem{
		{ID: "r2-e1", Key: "pytest::t2", Summary: "t2 — nil", Body: "line1\nTypeError: nil", ContentHash: "h2"},
		{ID: "r2-e2", Key: "pytest::t3", Summary: "t3 — new", Body: "expected 1\ngot 3", ContentHash: "h3_changed"},
		{ID: "r2-e3", Key: "pytest::t4", Summary: "t4 — reg", Body: "line1\nZeroDivisionError", ContentHash: "h4"},
	}

	res := ComputeDelta(prev, cur)
	if len(res.Fixed) != 1 || res.Fixed[0].Key != "pytest::t1" {
		t.Fatalf("expected t1 fixed, got %+v", res.Fixed)
	}
	if len(res.New) != 1 || res.New[0].Key != "pytest::t4" {
		t.Fatalf("expected t4 new, got %+v", res.New)
	}
	if len(res.Changed) != 1 || res.Changed[0].Current.Key != "pytest::t3" {
		t.Fatalf("expected t3 changed, got %+v", res.Changed)
	}
	if len(res.Unchanged) != 1 || res.Unchanged[0].Key != "pytest::t2" {
		t.Fatalf("expected t2 unchanged, got %+v", res.Unchanged)
	}

	rendered := Render(res, nil, RenderOptions{
		RunNumber:  2,
		CommandKey: "pytest",
		ParserName: "pytest",
		ExitCode:   1,
		RawTokens:  1200,
	})
	for _, want := range []string{"FIXED (-1):", "NEW (+1):", "CHANGED (~1):", "UNCHANGED (=1", "ZeroDivisionError"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("rendered output missing %q:\n%s", want, rendered)
		}
	}
	// Unchanged traceback body ("TypeError: nil" appears in summary, verify indented body not duplicated).
	if strings.Contains(rendered, "      line1\n      TypeError: nil") {
		t.Fatalf("unchanged body should have been omitted:\n%s", rendered)
	}
}

func TestAntiThrashDetectors(t *testing.T) {
	hist := &store.CommandHistory{
		CommandKey: "pytest",
		TotalRuns:  3,
		Runs: []store.RunSnapshot{
			{RunNumber: 1, WorkspaceHash: "wsA", DiagSetHash: "diagA", FailedCount: 4, ExitCode: 1},
			{RunNumber: 2, WorkspaceHash: "wsB", DiagSetHash: "diagB", FailedCount: 4, ExitCode: 1},
			{RunNumber: 3, WorkspaceHash: "wsC", DiagSetHash: "diagC", FailedCount: 4, ExitCode: 1},
		},
	}

	// Run 4 reverts to diagA + wsA (Oscillation + Stagnation).
	alerts := AnalyzeLoop(hist, "wsA", "diagA", 4, 1)
	foundOsc := false
	foundStag := false
	for _, a := range alerts {
		if a.Kind == AlertOscillation && a.Matched == 1 {
			foundOsc = true
		}
		if a.Kind == AlertStagnation {
			foundStag = true
		}
	}
	if !foundOsc {
		t.Fatalf("expected oscillation alert matching run #1, got %+v", alerts)
	}
	if !foundStag {
		t.Fatalf("expected stagnation alert, got %+v", alerts)
	}

	// Run with identical workspace hash as Run 3 -> NOOP alert.
	noopAlerts := AnalyzeLoop(hist, "wsC", "diagC", 4, 1)
	foundNoOp := false
	for _, a := range noopAlerts {
		if a.Kind == AlertNoOp {
			foundNoOp = true
		}
	}
	if !foundNoOp {
		t.Fatalf("expected noop alert, got %+v", noopAlerts)
	}
}

func BenchmarkComputeDeltaLarge(b *testing.B) {
	prev := &store.RunSnapshot{RunNumber: 1}
	cur := make([]store.DiagnosticItem, 0, 100)
	for i := 0; i < 100; i++ {
		it := store.DiagnosticItem{
			ID:          "r1-e",
			Key:         "pytest::tests/test_suite.py::test_case_" + string(rune('a'+(i%26))) + string(rune('0'+(i/26))),
			Summary:     "assertion failed on payload validation",
			Body:        strings.Repeat("    frame line in service.py:120 -> validate()\n", 20),
			ContentHash: "samehash",
		}
		prev.Items = append(prev.Items, it)
		if i > 2 {
			cur = append(cur, it)
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ComputeDelta(prev, cur)
	}
}
