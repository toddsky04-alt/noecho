package parser

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/toddsky04-alt/noecho/internal/sanitize"
	"github.com/toddsky04-alt/noecho/internal/store"
)

type genericParser struct{}

var reGenericError = regexp.MustCompile(`(?i)\b(error|fatal|panic|exception|traceback|failed|assertionerror|segmentation fault|cannot find|not found|denied)\b`)

func (genericParser) Name() string { return "generic" }

func (genericParser) Match(_, _ string) int { return 1 }

// Parse extracts semantic error clusters and deduplicates noisy repeated log lines
// so stateful diffing works cleanly for any arbitrary shell command.
func (genericParser) Parse(_ string, cleaned string, exitCode int) ParseResult {
	res := ParseResult{ParserName: "generic"}
	if cleaned == "" {
		if exitCode == 0 {
			res.SummaryLine = "command succeeded (no output)"
		} else {
			res.SummaryLine = fmt.Sprintf("command failed (exit %d, no output)", exitCode)
		}
		return res
	}

	rawLines := strings.Split(cleaned, "\n")

	// Collapse consecutive or identical noisy lines via normalized signature counting.
	type foldedLine struct {
		text  string
		norm  string
		count int
	}
	folded := make([]foldedLine, 0, len(rawLines))
	for _, l := range rawLines {
		norm := sanitize.NormalizeForSignature(l)
		if len(folded) > 0 && folded[len(folded)-1].norm == norm && norm != "" {
			folded[len(folded)-1].count++
			continue
		}
		folded = append(folded, foldedLine{text: l, norm: norm, count: 1})
	}

	// Extract error-bearing clusters (line + up to 6 following indented/context lines)
	// and deduplicate repeated identical multi-line error blocks.
	visited := make([]bool, len(folded))
	blockIndex := make(map[string]int)
	blockCounts := make([]int, 0)
	for i := 0; i < len(folded); i++ {
		if visited[i] || !reGenericError.MatchString(folded[i].text) {
			continue
		}
		visited[i] = true
		block := []string{formatFolded(folded[i].text, folded[i].count)}
		normParts := []string{folded[i].norm}
		for j := i + 1; j < len(folded) && j <= i+6; j++ {
			t := folded[j].text
			if strings.TrimSpace(t) == "" {
				break
			}
			if strings.HasPrefix(t, " ") || strings.HasPrefix(t, "\t") || strings.Contains(t, "at ") || strings.Contains(t, "File \"") {
				visited[j] = true
				block = append(block, formatFolded(t, folded[j].count))
				normParts = append(normParts, folded[j].norm)
			} else {
				break
			}
		}
		blockSig := sanitize.ShortHash(strings.Join(normParts, "\n"))
		if existingIdx, seen := blockIndex[blockSig]; seen {
			blockCounts[existingIdx]++
			continue
		}
		summary := strings.TrimSpace(folded[i].text)
		if len(summary) > 140 {
			summary = summary[:137] + "..."
		}
		blockIndex[blockSig] = len(res.Items)
		blockCounts = append(blockCounts, 1)
		res.Items = append(res.Items, store.DiagnosticItem{
			Key:     "generic::" + blockSig,
			Kind:    "error",
			Summary: summary,
			Body:    strings.Join(block, "\n"),
		})
	}
	for i, c := range blockCounts {
		if c > 1 {
			res.Items[i].Summary = fmt.Sprintf("%s [x%d]", res.Items[i].Summary, c)
			res.Items[i].Body = fmt.Sprintf("%s\n  (repeated %dx)", res.Items[i].Body, c)
		}
	}

	// If no explicit error lines were found (e.g., a passing command or custom log output),
	// keep a compact bounded tail block so diffs across runs still surface changes.
	if len(res.Items) == 0 {
		start := 0
		if len(folded) > 25 {
			start = len(folded) - 25
		}
		linesOut := make([]string, 0, len(folded)-start)
		if start > 0 {
			linesOut = append(linesOut, fmt.Sprintf("... (%d earlier lines folded) ...", start))
		}
		for i := start; i < len(folded); i++ {
			linesOut = append(linesOut, formatFolded(folded[i].text, folded[i].count))
		}
		kind := "block"
		if exitCode != 0 {
			kind = "error"
			res.FailedCount = 1
		}
		body := strings.Join(linesOut, "\n")
		first := strings.TrimSpace(folded[start].text)
		if len(first) > 100 {
			first = first[:97] + "..."
		}
		res.Items = append(res.Items, store.DiagnosticItem{
			Key:     "generic::output",
			Kind:    kind,
			Summary: first,
			Body:    body,
		})
	} else {
		res.FailedCount = len(res.Items)
	}

	if exitCode == 0 {
		res.SummaryLine = fmt.Sprintf("exit 0 (%d diagnostic blocks)", len(res.Items))
	} else {
		res.SummaryLine = fmt.Sprintf("exit %d (%d error blocks)", exitCode, res.FailedCount)
	}
	return res
}

func formatFolded(text string, count int) string {
	if count > 1 {
		return fmt.Sprintf("%s  [x%d]", text, count)
	}
	return text
}
