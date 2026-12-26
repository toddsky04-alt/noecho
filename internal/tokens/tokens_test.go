package tokens

import "testing"

func TestEstimate(t *testing.T) {
	if got := Estimate(""); got != 0 {
		t.Fatalf("empty string should be 0, got %d", got)
	}
	en := Estimate("The quick brown fox jumps over the lazy dog.")
	if en < 8 || en > 16 {
		t.Fatalf("unexpected english estimate: %d", en)
	}
	code := Estimate("func computeSemanticDelta(prevSnapshot *RunSnapshot) error { return nil }")
	if code < 12 || code > 30 {
		t.Fatalf("unexpected code estimate: %d", code)
	}
	ko := Estimate("효율적인 에이전트 컨텍스트 관리")
	if ko < 10 {
		t.Fatalf("expected CJK estimate >= 10, got %d", ko)
	}
}

func TestSavingsAndFormatting(t *testing.T) {
	if pct := SavingsPercent(1000, 100); pct != 90.0 {
		t.Fatalf("expected 90.0, got %.2f", pct)
	}
	if pct := SavingsPercent(100, 150); pct != 0 {
		t.Fatalf("negative savings should clamp to 0, got %.2f", pct)
	}
	if got := FormatCount(12500); got != "12.5k" {
		t.Fatalf("expected 12.5k, got %s", got)
	}
	if usd := EstimateCostUSD(1_000_000, 3.0); usd != 3.0 {
		t.Fatalf("expected 3.0, got %f", usd)
	}
}
