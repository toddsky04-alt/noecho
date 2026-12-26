package audit

import (
	"fmt"
	"html"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/toddsky04-alt/noecho/internal/tokens"
)

// AnalyzePath analyzes either a single .jsonl transcript file or recursively aggregates
// all .jsonl session transcripts under a directory.
func AnalyzePath(target string) (*Report, error) {
	info, err := os.Stat(target)
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", target, err)
	}
	if !info.IsDir() {
		return AnalyzeFile(target)
	}

	var files []string
	_ = filepath.WalkDir(target, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if strings.HasSuffix(strings.ToLower(d.Name()), ".jsonl") {
			files = append(files, p)
		}
		return nil
	})
	sort.Strings(files)
	if len(files) == 0 {
		return nil, fmt.Errorf("no .jsonl session transcripts found under %s", target)
	}

	agg := &Report{File: fmt.Sprintf("%s (%d sessions)", target, len(files))}
	for _, f := range files {
		sub, err := AnalyzeFile(f)
		if err != nil || sub.EventsAnalyzed == 0 {
			continue
		}
		agg.EventsAnalyzed += sub.EventsAnalyzed
		agg.CommandRuns += sub.CommandRuns
		agg.FileReads += sub.FileReads
		agg.TotalRawTokens += sub.TotalRawTokens
		agg.SimulatedNoEchoTok += sub.SimulatedNoEchoTok
		agg.DejaVuLossTokens += sub.DejaVuLossTokens
		agg.FileReadLossTokens += sub.FileReadLossTokens
		agg.NoiseLossTokens += sub.NoiseLossTokens
		agg.OscillationsFound += sub.OscillationsFound
		agg.RepeatedReads += sub.RepeatedReads
		agg.RepeatedCommands += sub.RepeatedCommands
		for _, fd := range sub.Findings {
			fd.Target = filepath.Base(f) + " :: " + fd.Target
			agg.Findings = append(agg.Findings, fd)
		}
	}

	agg.RecoverableTokens = agg.TotalRawTokens - agg.SimulatedNoEchoTok
	if agg.RecoverableTokens < 0 {
		agg.RecoverableTokens = 0
	}
	agg.RecoverablePct = tokens.SavingsPercent(agg.TotalRawTokens, agg.SimulatedNoEchoTok)
	agg.EstimatedSavedUSD = tokens.EstimateCostUSD(agg.RecoverableTokens, 3.00)

	sort.Slice(agg.Findings, func(i, j int) bool {
		return agg.Findings[i].WastedTok > agg.Findings[j].WastedTok
	})
	if len(agg.Findings) > 30 {
		agg.Findings = agg.Findings[:30]
	}
	return agg, nil
}

// RenderHTML generates a shareable, self-contained HTML forensic audit report.
func RenderHTML(r *Report) string {
	// Horizontal stacked breakdown bar (Deja-Vu vs Read Amp vs Noise vs Useful).
	total := r.TotalRawTokens
	if total <= 0 {
		total = 1
	}
	pctDeja := float64(r.DejaVuLossTokens) / float64(total) * 100
	pctRead := float64(r.FileReadLossTokens) / float64(total) * 100
	pctNoise := float64(r.NoiseLossTokens) / float64(total) * 100
	pctKeep := 100 - pctDeja - pctRead - pctNoise
	if pctKeep < 0 {
		pctKeep = 0
	}

	var rows strings.Builder
	limit := 20
	if len(r.Findings) < limit {
		limit = len(r.Findings)
	}
	for i := 0; i < limit; i++ {
		f := r.Findings[i]
		cls := "badge"
		if f.Category == "oscillation" {
			cls = "badge red"
		} else if f.Category == "deja_vu_command" {
			cls = "badge amber"
		}
		fmt.Fprintf(&rows, `<tr>
<td>#%d</td>
<td><span class="%s">%s</span></td>
<td class="mono">%s</td>
<td class="num"><strong>-%s</strong></td>
<td>%s</td>
</tr>`,
			i+1, cls, html.EscapeString(f.Category),
			html.EscapeString(f.Target),
			tokens.FormatCount(f.WastedTok),
			html.EscapeString(f.Description))
	}

	frontierUSD := tokens.EstimateCostUSD(r.RecoverableTokens, 5.00)
	stdUSD := tokens.EstimateCostUSD(r.RecoverableTokens, 3.00)

	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>noecho Forensic Loss Audit</title>
<style>
  :root { --bg:#090d16; --card:#111827; --border:#1f2937; --text:#e2e8f0; --muted:#94a3b8; --green:#10b981; --amber:#f59e0b; --red:#ef4444; --blue:#38bdf8; }
  * { box-sizing:border-box; }
  body { margin:0; padding:32px; background:var(--bg); color:var(--text); font-family:ui-sans-serif,system-ui,-apple-system,sans-serif; }
  .wrap { max-width:960px; margin:0 auto; }
  h1 { margin:0 0 6px; font-size:24px; letter-spacing:-0.02em; }
  .sub { color:var(--muted); font-size:13px; margin-bottom:22px; font-family:ui-monospace,monospace; }
  .grid { display:grid; grid-template-columns:repeat(auto-fit,minmax(200px,1fr)); gap:14px; margin-bottom:22px; }
  .card { background:var(--card); border:1px solid var(--border); border-radius:12px; padding:16px 18px; }
  .label { color:var(--muted); font-size:11px; text-transform:uppercase; letter-spacing:0.06em; }
  .val { font-size:28px; font-weight:700; margin-top:6px; }
  .val.green { color:var(--green); }
  .val.amber { color:var(--amber); }
  .val.red { color:var(--red); }
  .subval { color:var(--muted); font-size:12px; margin-top:4px; }
  .section { background:var(--card); border:1px solid var(--border); border-radius:12px; padding:18px 20px; margin-bottom:20px; }
  .section h2 { margin:0 0 12px; font-size:15px; color:#cbd5e1; }
  .bar { display:flex; height:22px; border-radius:8px; overflow:hidden; background:#1e293b; margin-bottom:10px; }
  .seg-deja { background:var(--amber); }
  .seg-read { background:var(--blue); }
  .seg-noise { background:#a855f7; }
  .seg-keep { background:var(--green); }
  .legend { display:flex; flex-wrap:wrap; gap:16px; font-size:12px; color:var(--muted); }
  .dot { display:inline-block; width:10px; height:10px; border-radius:2px; margin-right:6px; vertical-align:middle; }
  table { width:100%%; border-collapse:collapse; font-size:13px; }
  th { text-align:left; color:var(--muted); font-weight:600; border-bottom:1px solid var(--border); padding:8px; }
  td { border-bottom:1px solid #1e293b; padding:8px; vertical-align:middle; }
  .num { text-align:right; font-variant-numeric:tabular-nums; }
  .mono { font-family:ui-monospace,monospace; font-size:12px; }
  .badge { background:#0c4a6e; color:#7dd3fc; padding:2px 8px; border-radius:999px; font-size:11px; font-family:ui-monospace,monospace; }
  .badge.amber { background:#451a03; color:#fbbf24; }
  .badge.red { background:#450a0a; color:#fca5a5; }
</style>
</head>
<body>
<div class="wrap">
  <h1>noecho Forensic Session Loss Audit</h1>
  <div class="sub">source=%s &middot; %d events (%d runs, %d reads)</div>
  <div class="grid">
    <div class="card"><div class="label">Recoverable Loss</div><div class="val green">-%.1f%%</div><div class="subval">%s of %s tool tokens wasted</div></div>
    <div class="card"><div class="label">Est. Cost Recoverable</div><div class="val green">$%.4f</div><div class="subval">@$3/1M ($%.4f @$5/1M frontier)</div></div>
    <div class="card"><div class="label">Deja-Vu Outputs</div><div class="val amber">%s</div><div class="subval">%d repeated command runs</div></div>
    <div class="card"><div class="label">Oscillation Loops</div><div class="val red">%d</div><div class="subval">A &rarr; B &rarr; A ping-pong regressions</div></div>
  </div>
  <div class="section">
    <h2>Token Composition</h2>
    <div class="bar">
      <div class="seg-deja" style="width:%.1f%%" title="Deja-Vu Command Loss"></div>
      <div class="seg-read" style="width:%.1f%%" title="File Read Amplification"></div>
      <div class="seg-noise" style="width:%.1f%%" title="ANSI/Noise Loss"></div>
      <div class="seg-keep" style="width:%.1f%%" title="Signal Retained by noecho"></div>
    </div>
    <div class="legend">
      <span><span class="dot" style="background:var(--amber)"></span>Deja-Vu Commands (%s tok)</span>
      <span><span class="dot" style="background:var(--blue)"></span>File Read Amplification (%s tok)</span>
      <span><span class="dot" style="background:#a855f7"></span>ANSI/Noise (%s tok)</span>
      <span><span class="dot" style="background:var(--green)"></span>Signal Retained (%s tok)</span>
    </div>
  </div>
  <div class="section">
    <h2>Top Loss Hotspots</h2>
    <table>
      <thead><tr><th>Rank</th><th>Category</th><th>Target</th><th class="num">Wasted Tok</th><th>Diagnosis</th></tr></thead>
      <tbody>%s</tbody>
    </table>
  </div>
</div>
</body>
</html>`,
		html.EscapeString(r.File), r.EventsAnalyzed, r.CommandRuns, r.FileReads,
		r.RecoverablePct, tokens.FormatCount(r.RecoverableTokens), tokens.FormatCount(r.TotalRawTokens),
		stdUSD, frontierUSD,
		tokens.FormatCount(r.DejaVuLossTokens), r.RepeatedCommands,
		r.OscillationsFound,
		pctDeja, pctRead, pctNoise, pctKeep,
		tokens.FormatCount(r.DejaVuLossTokens),
		tokens.FormatCount(r.FileReadLossTokens),
		tokens.FormatCount(r.NoiseLossTokens),
		tokens.FormatCount(r.SimulatedNoEchoTok),
		rows.String(),
	)
}
