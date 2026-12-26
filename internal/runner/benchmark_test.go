package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toddsky04-alt/noecho/internal/reader"
	"github.com/toddsky04-alt/noecho/internal/store"
	"github.com/toddsky04-alt/noecho/internal/tokens"
)

// TestRealisticTenTurnSavingsBenchmark verifies token savings across a realistic
// 10-turn iterative debugging session (6 pytest runs + 4 file reads).
func TestRealisticTenTurnSavingsBenchmark(t *testing.T) {
	tmp := t.TempDir()
	ws := filepath.Join(tmp, "repo")
	_ = os.MkdirAll(ws, 0o755)
	stStore := store.New(filepath.Join(tmp, "state"))
	eng := New(stStore)

	// Build a realistic 160-line Python service file.
	var codeLines []string
	codeLines = append(codeLines, "class OrderService:")
	for i := 1; i <= 15; i++ {
		codeLines = append(codeLines,
			fmt.Sprintf("    def handler_%02d(self, order_id: int, amount: float) -> dict:", i),
			fmt.Sprintf("        if amount < 0: raise ValueError('invalid amount for handler_%02d')", i),
			"        fee = round(amount * 0.029 + 0.30, 2)",
			"        net = round(amount - fee, 2)",
			"        return {'order_id': order_id, 'gross': amount, 'fee': fee, 'net': net}",
			"",
		)
	}
	filePath := filepath.Join(ws, "order_service.py")
	v1 := strings.Join(codeLines, "\n") + "\n"
	_ = os.WriteFile(filePath, []byte(v1), 0o644)

	// Helper to synthesize a verbose pytest output with K failing tests.
	makePytest := func(failing []int) string {
		var b strings.Builder
		b.WriteString("============================= test session starts ==============================\n")
		b.WriteString("platform linux -- Python 3.12.0, pytest-8.3.0\ncollected 60 items\n\n")
		b.WriteString("tests/test_orders.py " + strings.Repeat(".", 60-len(failing)) + strings.Repeat("F", len(failing)) + " [100%]\n\n")
		b.WriteString("=================================== FAILURES ===================================\n")
		for _, id := range failing {
			fmt.Fprintf(&b, "_____________________________ test_handler_%02d __________________________________\n", id)
			fmt.Fprintf(&b, "tests/test_orders.py:%d: in test_handler_%02d\n", 10+id*8, id)
			fmt.Fprintf(&b, "    res = svc.handler_%02d(order_id=%d, amount=100.0)\n", id, id)
			fmt.Fprintf(&b, "order_service.py:%d: in handler_%02d\n", id*6, id)
			b.WriteString("    fee = round(amount * 0.029 + 0.30, 2)\n")
			b.WriteString("    net = round(amount - fee, 2)\n")
			fmt.Fprintf(&b, "E   AssertionError: assert {'net': 96.8} == {'net': 97.0} for handler_%02d\n", id)
		}
		b.WriteString("=========================== short test summary info ============================\n")
		for _, id := range failing {
			fmt.Fprintf(&b, "FAILED tests/test_orders.py::test_handler_%02d - AssertionError: assert 96.8 == 97.0\n", id)
		}
		fmt.Fprintf(&b, "========================= %d failed, %d passed in 1.42s =========================\n", len(failing), 60-len(failing))
		return b.String()
	}

	rawTotal := 0
	emitTotal := 0

	// 6 iterative pytest runs fixing 2 tests per run.
	schedules := [][]int{
		{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12},
		{3, 4, 5, 6, 7, 8, 9, 10, 11, 12},
		{5, 6, 7, 8, 9, 10, 11, 12},
		{7, 8, 9, 10, 11, 12},
		{9, 10, 11, 12},
		{11, 12},
	}
	for i, failing := range schedules {
		_ = os.WriteFile(filePath, []byte(fmt.Sprintf("# edit %d\n%s", i, v1)), 0o644)
		out, err := eng.Ingest(IngestOptions{
			Workspace:  ws,
			SessionID:  "bench",
			CommandKey: "pytest",
			Command:    "pytest",
			RawOutput:  makePytest(failing),
			ExitCode:   1,
		})
		if err != nil {
			t.Fatal(err)
		}
		rawTotal += out.RawTokens
		emitTotal += out.EmittedTokens
	}

	// 4 file reads: outline -> full -> unchanged -> 1-line edit delta.
	st, _ := stStore.Load(ws, "bench")
	r1, _ := reader.Read(st, filePath, reader.Options{Outline: true})
	r2, _ := reader.Read(st, filePath, reader.Options{})
	r3, _ := reader.Read(st, filePath, reader.Options{})
	v2 := strings.Replace(v1, "0.029", "0.025", 1)
	_ = os.WriteFile(filePath, []byte(fmt.Sprintf("# edit 5\n%s", v2)), 0o644)
	r4, _ := reader.Read(st, filePath, reader.Options{})
	for _, r := range []*reader.ReadResult{r1, r2, r3, r4} {
		rawTotal += r.RawTokens
		emitTotal += r.EmittedTokens
	}

	pct := tokens.SavingsPercent(rawTotal, emitTotal)
	t.Logf("10-turn realistic session: raw=%d tok, emitted=%d tok, saved=%d tok (-%.1f%%)",
		rawTotal, emitTotal, rawTotal-emitTotal, pct)
	if pct < 55.0 {
		t.Fatalf("expected >=55%% overall token savings across 10-turn session, got %.1f%%", pct)
	}
}
