package sanitize

import (
	"strings"
	"testing"
)

func TestCleanANSIAndProgressBars(t *testing.T) {
	raw := "\x1b[31mERROR:\x1b[0m build failed\r\nDownloading [##    ] 20%\rDownloading [######] 100%\n\n\n\nDone   \n"
	got := Clean(raw)
	if strings.Contains(got, "\x1b[") {
		t.Fatalf("ANSI escape leaked: %q", got)
	}
	if strings.Contains(got, "20%") {
		t.Fatalf("stale spinner frame leaked: %q", got)
	}
	if !strings.Contains(got, "100%") {
		t.Fatalf("final progress frame missing: %q", got)
	}
	if strings.Contains(got, "\n\n\n") {
		t.Fatalf("excessive blank lines not collapsed: %q", got)
	}
}

func TestNormalizeForSignatureStability(t *testing.T) {
	a := "2026-12-26T10:15:01Z panic at 0x7f12ab34cd56 in 0.412s (req 550e8400-e29b-41d4-a716-446655440000)"
	b := "2026-12-26T10:19:55Z panic at 0xdeadbeef0001 in 1.205s (req 123e4567-e89b-12d3-a456-426614174000)"
	if NormalizeForSignature(a) != NormalizeForSignature(b) {
		t.Fatalf("signatures should match:\n  a=%q\n  b=%q", NormalizeForSignature(a), NormalizeForSignature(b))
	}
}
