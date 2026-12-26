package delta

import (
	"fmt"
	"sort"
	"strings"

	"github.com/toddsky04-alt/noecho/internal/sanitize"
	"github.com/toddsky04-alt/noecho/internal/store"
)

// ChangedItem pairs the previous and current version of a diagnostic whose content changed.
type ChangedItem struct {
	Previous store.DiagnosticItem
	Current  store.DiagnosticItem
	Diff     string
}

// Result captures the semantic delta between the previous run and the current run.
type Result struct {
	IsFirstRun bool
	Fixed      []store.DiagnosticItem
	New        []store.DiagnosticItem
	Changed    []ChangedItem
	Unchanged  []store.DiagnosticItem
}

// ComputeDiagSetHash computes an order-independent hash over the current diagnostic keys and content hashes.
func ComputeDiagSetHash(items []store.DiagnosticItem) string {
	if len(items) == 0 {
		return "clean"
	}
	parts := make([]string, len(items))
	for i, it := range items {
		parts[i] = it.Key + "=" + it.ContentHash
	}
	sort.Strings(parts)
	return sanitize.ShortHash(strings.Join(parts, "\n"))
}

// ComputeDelta diffs the current run's diagnostic items against the previous run.
func ComputeDelta(prev *store.RunSnapshot, cur []store.DiagnosticItem) Result {
	if prev == nil {
		return Result{
			IsFirstRun: true,
			New:        cur,
		}
	}

	prevByKey := make(map[string]store.DiagnosticItem, len(prev.Items))
	for _, it := range prev.Items {
		prevByKey[it.Key] = it
	}
	curByKey := make(map[string]store.DiagnosticItem, len(cur))
	for _, it := range cur {
		curByKey[it.Key] = it
	}

	var res Result
	for _, it := range prev.Items {
		if _, exists := curByKey[it.Key]; !exists {
			res.Fixed = append(res.Fixed, it)
		}
	}

	for _, it := range cur {
		old, existed := prevByKey[it.Key]
		if !existed {
			res.New = append(res.New, it)
			continue
		}
		if old.ContentHash == it.ContentHash {
			res.Unchanged = append(res.Unchanged, it)
		} else {
			diff := UnifiedDiff(
				strings.Split(old.Body, "\n"),
				strings.Split(it.Body, "\n"),
				2,
			)
			res.Changed = append(res.Changed, ChangedItem{
				Previous: old,
				Current:  it,
				Diff:     diff,
			})
		}
	}
	return res
}

// diffOp represents an edit script operation.
type diffOp struct {
	kind    byte // ' ', '-', '+'
	oldLine int  // 1-indexed
	newLine int  // 1-indexed
	text    string
}

// UnifiedDiff produces a compact unified diff with exact line numbers using a fast
// bounded LCS algorithm with prefix/suffix trimming.
func UnifiedDiff(oldLines, newLines []string, context int) string {
	if context < 0 {
		context = 0
	}

	// Trim common prefix and suffix to keep DP tiny even on large files.
	prefix := 0
	minLen := len(oldLines)
	if len(newLines) < minLen {
		minLen = len(newLines)
	}
	for prefix < minLen && oldLines[prefix] == newLines[prefix] {
		prefix++
	}

	suffix := 0
	for suffix < (len(oldLines)-prefix) && suffix < (len(newLines)-prefix) &&
		oldLines[len(oldLines)-1-suffix] == newLines[len(newLines)-1-suffix] {
		suffix++
	}

	oldMid := oldLines[prefix : len(oldLines)-suffix]
	newMid := newLines[prefix : len(newLines)-suffix]

	if len(oldMid) == 0 && len(newMid) == 0 {
		return ""
	}

	var ops []diffOp
	for i := 0; i < prefix; i++ {
		ops = append(ops, diffOp{kind: ' ', oldLine: i + 1, newLine: i + 1, text: oldLines[i]})
	}

	// Guard against quadratic memory on huge middle regions (> 1500 x 1500).
	if len(oldMid)*len(newMid) > 2_250_000 {
		for i, l := range oldMid {
			ops = append(ops, diffOp{kind: '-', oldLine: prefix + i + 1, text: l})
		}
		for j, l := range newMid {
			ops = append(ops, diffOp{kind: '+', newLine: prefix + j + 1, text: l})
		}
	} else {
		midOps := lcsDiff(oldMid, newMid, prefix)
		ops = append(ops, midOps...)
	}

	oldTailStart := len(oldLines) - suffix
	newTailStart := len(newLines) - suffix
	for i := 0; i < suffix; i++ {
		ops = append(ops, diffOp{
			kind:    ' ',
			oldLine: oldTailStart + i + 1,
			newLine: newTailStart + i + 1,
			text:    oldLines[oldTailStart+i],
		})
	}

	return formatHunks(ops, context)
}

func lcsDiff(a, b []string, offset int) []diffOp {
	m, n := len(a), len(b)
	// DP table of LCS lengths from bottom-right.
	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	for i := m - 1; i >= 0; i-- {
		for j := n - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}

	ops := make([]diffOp, 0, m+n)
	i, j := 0, 0
	for i < m && j < n {
		if a[i] == b[j] {
			ops = append(ops, diffOp{kind: ' ', oldLine: offset + i + 1, newLine: offset + j + 1, text: a[i]})
			i++
			j++
		} else if dp[i+1][j] >= dp[i][j+1] {
			ops = append(ops, diffOp{kind: '-', oldLine: offset + i + 1, text: a[i]})
			i++
		} else {
			ops = append(ops, diffOp{kind: '+', newLine: offset + j + 1, text: b[j]})
			j++
		}
	}
	for ; i < m; i++ {
		ops = append(ops, diffOp{kind: '-', oldLine: offset + i + 1, text: a[i]})
	}
	for ; j < n; j++ {
		ops = append(ops, diffOp{kind: '+', newLine: offset + j + 1, text: b[j]})
	}
	return ops
}

func formatHunks(ops []diffOp, context int) string {
	type span struct{ start, end int }
	var spans []span
	for i, op := range ops {
		if op.kind == ' ' {
			continue
		}
		s := i - context
		if s < 0 {
			s = 0
		}
		e := i + context
		if e >= len(ops) {
			e = len(ops) - 1
		}
		if len(spans) > 0 && s <= spans[len(spans)-1].end+1 {
			spans[len(spans)-1].end = e
		} else {
			spans = append(spans, span{start: s, end: e})
		}
	}
	if len(spans) == 0 {
		return ""
	}

	var b strings.Builder
	for _, sp := range spans {
		oldStart, oldCount := 0, 0
		newStart, newCount := 0, 0
		for i := sp.start; i <= sp.end; i++ {
			op := ops[i]
			if op.kind == ' ' || op.kind == '-' {
				if oldStart == 0 {
					oldStart = op.oldLine
				}
				oldCount++
			}
			if op.kind == ' ' || op.kind == '+' {
				if newStart == 0 {
					newStart = op.newLine
				}
				newCount++
			}
		}
		fmt.Fprintf(&b, "@@ -%d,%d +%d,%d @@\n", oldStart, oldCount, newStart, newCount)
		for i := sp.start; i <= sp.end; i++ {
			op := ops[i]
			switch op.kind {
			case '+':
				fmt.Fprintf(&b, "+%4d | %s\n", op.newLine, op.text)
			case '-':
				fmt.Fprintf(&b, "-%4d | %s\n", op.oldLine, op.text)
			default:
				fmt.Fprintf(&b, " %4d | %s\n", op.newLine, op.text)
			}
		}
	}
	return strings.TrimRight(b.String(), "\n")
}
