package audit

import (
	"path/filepath"
	"testing"
)

func TestAnalyzeSampleTranscript(t *testing.T) {
	sample := filepath.Join("..", "..", "examples", "sample-session.jsonl")
	rep, err := AnalyzeFile(sample)
	if err != nil {
		t.Fatalf("AnalyzeFile failed: %v", err)
	}
	if rep.EventsAnalyzed != 6 {
		t.Fatalf("expected 6 events, got %d", rep.EventsAnalyzed)
	}
	if rep.OscillationsFound < 1 {
		t.Fatalf("expected oscillation to be detected in sample session, got %d", rep.OscillationsFound)
	}
	if rep.RecoverableTokens <= 0 || rep.RecoverablePct < 30.0 {
		t.Fatalf("expected significant recoverable token savings, got %d (%.1f%%)", rep.RecoverableTokens, rep.RecoverablePct)
	}
	if rep.FileReadLossTokens <= 0 || rep.DejaVuLossTokens <= 0 {
		t.Fatalf("expected both file read and deja-vu loss > 0, got file=%d dejavu=%d", rep.FileReadLossTokens, rep.DejaVuLossTokens)
	}
}
