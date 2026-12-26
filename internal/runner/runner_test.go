package runner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toddsky04-alt/noecho/internal/report"
	"github.com/toddsky04-alt/noecho/internal/store"
)

func TestRunnerEndToEndDeltaAndCacheNoOp(t *testing.T) {
	tmp := t.TempDir()
	ws := filepath.Join(tmp, "repo")
	_ = os.MkdirAll(ws, 0o755)
	_ = os.WriteFile(filepath.Join(ws, "app.py"), []byte("x = 1\n"), 0o644)

	stStore := store.New(filepath.Join(tmp, "state"))
	eng := New(stStore)

	// Run 1: Real command emitting 3 compiler errors.
	cmd := `printf 'src/a.ts(10,2): error TS2322: bad string\nsrc/b.ts(20,4): error TS2339: missing prop\nsrc/c.ts(30,1): error TS7006: implicit any\n' && exit 2`
	o1, err := eng.Run(context.Background(), RunOptions{
		Workspace:  ws,
		SessionID:  "e2e",
		Args:       []string{cmd},
		Shell:      true,
		CommandKey: "tsc",
	})
	if err != nil {
		t.Fatal(err)
	}
	if o1.ExitCode != 2 || o1.RunNumber != 1 {
		t.Fatalf("unexpected run 1: exit=%d run=%d", o1.ExitCode, o1.RunNumber)
	}

	// Run 2 with --cache-noop and unchanged workspace -> short-circuit!
	o2, err := eng.Run(context.Background(), RunOptions{
		Workspace:  ws,
		SessionID:  "e2e",
		Args:       []string{"echo SHOULD_NOT_RUN"},
		Shell:      true,
		CommandKey: "tsc",
		CacheNoOp:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !o2.Cached || o2.ExitCode != 2 {
		t.Fatalf("expected cached no-op with exit=2, got cached=%v exit=%d", o2.Cached, o2.ExitCode)
	}
	if !strings.Contains(o2.Rendered, "NO-OP RE-RUN") {
		t.Fatalf("expected NO-OP RE-RUN alert:\n%s", o2.Rendered)
	}

	// Edit file so workspace fingerprint changes, then fix 1 error.
	_ = os.WriteFile(filepath.Join(ws, "app.py"), []byte("x = 2\n"), 0o644)
	cmd2 := `printf 'src/b.ts(20,4): error TS2339: missing prop\nsrc/c.ts(30,1): error TS7006: implicit any\n' && exit 2`
	o3, err := eng.Run(context.Background(), RunOptions{
		Workspace:  ws,
		SessionID:  "e2e",
		Args:       []string{cmd2},
		Shell:      true,
		CommandKey: "tsc",
		CacheNoOp:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if o3.Cached {
		t.Fatal("should not have used cache after file edit")
	}
	if !strings.Contains(o3.Rendered, "FIXED (-1):") {
		t.Fatalf("expected 1 fixed error:\n%s", o3.Rendered)
	}

	// Verify HTML report renders cleanly.
	st, err := stStore.Load(ws, "e2e")
	if err != nil {
		t.Fatal(err)
	}
	html := report.RenderHTML(st)
	if !strings.Contains(html, "noecho Session Efficiency Report") || !strings.Contains(html, "<svg") {
		t.Fatalf("invalid HTML report generated")
	}
}
