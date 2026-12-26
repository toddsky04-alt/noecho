package delta

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/toddsky04-alt/noecho/internal/store"
)

// TrajectoryMetrics captures formal per-turn convergence and self-feedback signals.
type TrajectoryMetrics struct {
	LyapunovPotential int     `json:"lyapunov_potential"` // Phi_t = |D_t|
	LyapunovDelta     int     `json:"lyapunov_delta"`     // Phi_t - Phi_{t-1} (<0 means progress)
	FixVelocity       int     `json:"fix_velocity"`       // |D_{t-1} \ D_t|
	RegressionCount   int     `json:"regression_count"`   // |D_t \ D_{t-1}|
	JaccardChurn      float64 `json:"jaccard_churn"`      // 1 - |intersection|/|union|
	EchoRatio         float64 `json:"echo_ratio"`         // |unchanged| / |D_t|
	CausalHits        int     `json:"causal_hits"`        // NEW/CHANGED items touching recently modified files
}

// ComputeMetrics calculates formal progress and echo metrics from a semantic delta.
func ComputeMetrics(prev *store.RunSnapshot, cur []store.DiagnosticItem, dRes Result, changedFiles []string) TrajectoryMetrics {
	phiCur := len(cur)
	phiPrev := 0
	if prev != nil {
		phiPrev = len(prev.Items)
	}

	m := TrajectoryMetrics{
		LyapunovPotential: phiCur,
		LyapunovDelta:     phiCur - phiPrev,
		FixVelocity:       len(dRes.Fixed),
		RegressionCount:   len(dRes.New),
	}

	if phiCur > 0 {
		m.EchoRatio = math.Round((float64(len(dRes.Unchanged))/float64(phiCur))*1000) / 1000
	}

	// Jaccard distance between previous and current diagnostic key sets.
	if prev != nil {
		union := len(dRes.Fixed) + len(dRes.New) + len(dRes.Changed) + len(dRes.Unchanged)
		inter := len(dRes.Changed) + len(dRes.Unchanged)
		if union > 0 {
			m.JaccardChurn = math.Round((1.0-float64(inter)/float64(union))*1000) / 1000
		}
	}

	if len(changedFiles) > 0 {
		for _, it := range dRes.New {
			if MatchesChangedFile(it.File, changedFiles) {
				m.CausalHits++
			}
		}
		for _, ch := range dRes.Changed {
			if MatchesChangedFile(ch.Current.File, changedFiles) {
				m.CausalHits++
			}
		}
	}
	return m
}

// MatchesChangedFile returns true if diagnostic file path corresponds to any file modified
// since the previous run (handling relative/absolute/base-name variations).
func MatchesChangedFile(diagFile string, changedFiles []string) bool {
	if diagFile == "" || len(changedFiles) == 0 {
		return false
	}
	normDiag := filepath.ToSlash(strings.TrimPrefix(diagFile, "./"))
	baseDiag := filepath.Base(normDiag)
	for _, cf := range changedFiles {
		normCF := filepath.ToSlash(strings.TrimPrefix(cf, "./"))
		if normDiag == normCF || strings.HasSuffix(normCF, "/"+normDiag) || strings.HasSuffix(normDiag, "/"+normCF) {
			return true
		}
		// Match test file <-> implementation file pair (e.g., billing.py <-> test_billing.py or calc.go <-> calc_test.go).
		baseCF := filepath.Base(normCF)
		stemCF := strings.TrimSuffix(baseCF, filepath.Ext(baseCF))
		if stemCF != "" && len(stemCF) >= 3 && strings.Contains(baseDiag, stemCF) {
			return true
		}
	}
	return false
}

// FormatProgressNote produces a compact 1-line progress telemetry string when helpful.
func FormatProgressNote(m TrajectoryMetrics, changedFiles []string) string {
	dir := "flat"
	if m.LyapunovDelta < 0 {
		dir = fmt.Sprintf("improving (%d)", m.LyapunovDelta)
	} else if m.LyapunovDelta > 0 {
		dir = fmt.Sprintf("regressing (+%d)", m.LyapunovDelta)
	}
	if len(changedFiles) > 0 && m.CausalHits > 0 {
		return fmt.Sprintf("progress=%s | churn=%.2f | causal_edit_matches=%d", dir, m.JaccardChurn, m.CausalHits)
	}
	return fmt.Sprintf("progress=%s | churn=%.2f", dir, m.JaccardChurn)
}
