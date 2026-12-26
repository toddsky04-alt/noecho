package report

import (
	"strings"
	"testing"

	"github.com/toddsky04-alt/noecho/internal/store"
)

func TestSummaryTerminalAndHTML(t *testing.T) {
	st := &store.SessionState{
		SessionID: "test-sess",
		Workspace: "/repo",
		Events: []store.LedgerEvent{
			{Seq: 1, Kind: "run", Key: "pytest", RawTokens: 4000, EmittedTokens: 800, SavedTokens: 3200},
			{Seq: 2, Kind: "run", Key: "pytest", RawTokens: 3800, EmittedTokens: 250, SavedTokens: 3550, Flags: []string{"oscillation"}},
			{Seq: 3, Kind: "read", Key: "app.py", RawTokens: 1200, EmittedTokens: 35, SavedTokens: 1165, Flags: []string{"unchanged_file"}},
		},
	}

	sum := ComputeSummary(st)
	if sum.TotalRawTok != 9000 || sum.TotalEmitTok != 1085 || sum.TotalSavedTok != 7915 {
		t.Fatalf("unexpected totals: %+v", sum)
	}
	if sum.Oscillations != 1 || sum.UnchangedReads != 1 {
		t.Fatalf("unexpected flag counts: %+v", sum)
	}

	term := FormatTerminal(st)
	if !strings.Contains(term, "Tokens Saved") || !strings.Contains(term, "pytest") {
		t.Fatalf("unexpected terminal report:\n%s", term)
	}

	html := RenderHTML(st)
	if !strings.Contains(html, "<!DOCTYPE html>") || !strings.Contains(html, "<svg") || !strings.Contains(html, "oscillation") {
		t.Fatalf("unexpected HTML report")
	}
}
