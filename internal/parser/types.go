package parser

import (
	"fmt"
	"strings"

	"github.com/toddsky04-alt/noecho/internal/sanitize"
	"github.com/toddsky04-alt/noecho/internal/store"
)

// ParseResult is the structured semantic representation of one command invocation's output.
type ParseResult struct {
	ParserName   string
	PassedCount  int
	FailedCount  int
	WarningCount int
	Items        []store.DiagnosticItem
	SummaryLine  string
}

// Parser parses sanitized command output into structured semantic units.
type Parser interface {
	Name() string
	// Match returns a confidence score (0-100). Highest >0 wins; generic returns 1.
	Match(command, cleaned string) int
	Parse(command, cleaned string, exitCode int) ParseResult
}

// finalizeItems assigns deterministic content hashes and sequential short drill IDs.
func finalizeItems(prefix string, items []store.DiagnosticItem) []store.DiagnosticItem {
	seenKey := make(map[string]int, len(items))
	out := make([]store.DiagnosticItem, 0, len(items))
	for _, it := range items {
		it.Summary = strings.TrimSpace(it.Summary)
		it.Body = strings.TrimSpace(it.Body)
		if it.Body == "" {
			it.Body = it.Summary
		}
		if it.Key == "" {
			it.Key = prefix + "::" + sanitize.ShortHash(sanitize.NormalizeForSignature(it.Summary))
		}
		// Ensure unique keys if the same location emits multiple distinct diagnostics.
		if c := seenKey[it.Key]; c > 0 {
			it.Key = fmt.Sprintf("%s#%d", it.Key, c+1)
		}
		seenKey[it.Key]++
		it.ContentHash = sanitize.ShortHash(sanitize.NormalizeForSignature(it.Body))
		out = append(out, it)
	}
	return out
}

// AutoParse selects the best matching semantic parser for (command, cleanedOutput) and parses it.
func AutoParse(command, cleaned string, exitCode int) ParseResult {
	parsers := []Parser{
		pytestParser{},
		goTestParser{},
		jsVitestParser{},
		cargoParser{},
		compilerParser{},
		genericParser{},
	}

	best := parsers[len(parsers)-1]
	bestScore := 0
	for _, p := range parsers {
		score := p.Match(command, cleaned)
		if score > bestScore {
			bestScore = score
			best = p
		}
	}
	res := best.Parse(command, cleaned, exitCode)
	if res.ParserName == "" {
		res.ParserName = best.Name()
	}
	res.Items = finalizeItems(res.ParserName, res.Items)
	if res.FailedCount == 0 {
		for _, it := range res.Items {
			if it.Kind == "test_fail" || it.Kind == "error" {
				res.FailedCount++
			}
		}
	}
	return res
}
