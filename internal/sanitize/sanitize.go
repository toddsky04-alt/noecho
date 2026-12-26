package sanitize

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
)

var (
	// ANSI CSI sequences, OSC sequences, and single-char escapes.
	ansiRe = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b[@-Z\\-_]`)

	// Volatile patterns stripped when computing semantic signatures so identical errors
	// across repeated runs map to the exact same key.
	reTimestamp = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:?\d{2})?\b`)
	reTimeOnly  = regexp.MustCompile(`\b\d{2}:\d{2}:\d{2}(?:\.\d+)?\b`)
	reHexAddr   = regexp.MustCompile(`\b0x[0-9a-fA-F]{6,16}\b`)
	reDuration  = regexp.MustCompile(`\b\d+(?:\.\d+)?\s*(?:ms|µs|us|ns|sec|secs|s)\b`)
	reTempPath  = regexp.MustCompile(`(?:/tmp|/var/folders)/[^\s:'")]+`)
	reUUID      = regexp.MustCompile(`\b[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\b`)
	reMultiWS   = regexp.MustCompile(`[ \t]+`)
)

// Clean removes ANSI escape codes, collapses terminal carriage-return progress animations,
// normalizes line endings, trims trailing spaces, and collapses excessive blank lines.
func Clean(raw string) string {
	if raw == "" {
		return ""
	}
	// Strip ANSI escapes first so \r handling works on clean text.
	s := ansiRe.ReplaceAllString(raw, "")
	// Normalize CRLF to LF before handling standalone CR (progress bars / spinners).
	s = strings.ReplaceAll(s, "\r\n", "\n")

	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	blankRun := 0

	for _, line := range lines {
		// If a line contains standalone \r (spinner/progress overwrite), keep only the last non-empty segment.
		if strings.ContainsRune(line, '\r') {
			parts := strings.Split(line, "\r")
			chosen := ""
			for i := len(parts) - 1; i >= 0; i-- {
				if strings.TrimSpace(parts[i]) != "" {
					chosen = parts[i]
					break
				}
			}
			line = chosen
		}
		line = strings.TrimRight(line, " \t")
		if line == "" {
			blankRun++
			if blankRun <= 1 {
				out = append(out, "")
			}
			continue
		}
		blankRun = 0
		out = append(out, line)
	}

	return strings.TrimSpace(strings.Join(out, "\n"))
}

// NormalizeForSignature strips volatile runtime noise (timestamps, memory addresses,
// durations, UUIDs, temp paths) to yield a stable string for semantic deduplication.
func NormalizeForSignature(s string) string {
	s = strings.TrimSpace(s)
	s = reTimestamp.ReplaceAllString(s, "<TS>")
	s = reTimeOnly.ReplaceAllString(s, "<TIME>")
	s = reUUID.ReplaceAllString(s, "<UUID>")
	s = reHexAddr.ReplaceAllString(s, "<ADDR>")
	s = reDuration.ReplaceAllString(s, "<DUR>")
	s = reTempPath.ReplaceAllString(s, "<TMP>")
	s = reMultiWS.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// ShortHash returns the first 12 hex chars of SHA-256 of s.
func ShortHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:6])
}
