package report

import (
	"fmt"
	"html"
	"sort"
	"strings"

	"github.com/toddsky04-alt/noecho/internal/store"
	"github.com/toddsky04-alt/noecho/internal/tokens"
)

// Summary aggregates session-wide efficiency metrics.
type Summary struct {
	SessionID      string
	Workspace      string
	TotalEvents    int
	RunEvents      int
	ReadEvents     int
	DrillEvents    int
	TotalRawTok    int
	TotalEmitTok   int
	TotalSavedTok  int
	SavingsPct     float64
	NoOpsCaught    int
	Oscillations   int
	Stagnations    int
	UnchangedReads int
	DeltaReads     int
	OutlineReads   int
	CachedRuns     int
}

// ComputeSummary calculates aggregated session metrics from SessionState.
func ComputeSummary(st *store.SessionState) Summary {
	s := Summary{
		SessionID:   st.SessionID,
		Workspace:   st.Workspace,
		TotalEvents: len(st.Events),
	}
	for _, ev := range st.Events {
		s.TotalRawTok += ev.RawTokens
		s.TotalEmitTok += ev.EmittedTokens
		s.TotalSavedTok += ev.SavedTokens
		switch ev.Kind {
		case "run", "ingest":
			s.RunEvents++
		case "read":
			s.ReadEvents++
		case "drill":
			s.DrillEvents++
		}
		for _, fl := range ev.Flags {
			switch fl {
			case "noop":
				s.NoOpsCaught++
			case "oscillation":
				s.Oscillations++
			case "stagnation":
				s.Stagnations++
			case "unchanged_file":
				s.UnchangedReads++
			case "delta_file":
				s.DeltaReads++
			case "outline":
				s.OutlineReads++
			case "cached":
				s.CachedRuns++
			}
		}
	}
	s.TotalSavedTok = s.TotalRawTok - s.TotalEmitTok
	if s.TotalSavedTok < 0 {
		s.TotalSavedTok = 0
	}
	s.SavingsPct = tokens.SavingsPercent(s.TotalRawTok, s.TotalEmitTok)
	return s
}

// FormatTerminal renders a concise, information-dense terminal efficiency dashboard.
func FormatTerminal(st *store.SessionState) string {
	s := ComputeSummary(st)
	var b strings.Builder
	fmt.Fprintf(&b, "noecho Session Efficiency Ledger [%s]\n", s.SessionID)
	fmt.Fprintf(&b, "Workspace: %s\n", s.Workspace)
	b.WriteString(strings.Repeat("=", 66) + "\n")
	if s.TotalEvents == 0 {
		b.WriteString("No events recorded yet. Try `noecho run -- <cmd>` or `noecho read <file>`.\n")
		return b.String()
	}

	fmt.Fprintf(&b, "Operations     : %d total (%d runs, %d reads, %d drills)\n", s.TotalEvents, s.RunEvents, s.ReadEvents, s.DrillEvents)
	fmt.Fprintf(&b, "Raw Tokens     : %s\n", tokens.FormatCount(s.TotalRawTok))
	fmt.Fprintf(&b, "Emitted Tokens : %s\n", tokens.FormatCount(s.TotalEmitTok))
	fmt.Fprintf(&b, "Tokens Saved   : %s (-%.1f%%)  %s\n",
		tokens.FormatCount(s.TotalSavedTok), s.SavingsPct, asciiBar(s.SavingsPct, 22))
	b.WriteString("\nAnti-Thrash & Deduplication Catches:\n")
	fmt.Fprintf(&b, "  No-Op Re-runs : %d (%d short-circuited)\n", s.NoOpsCaught, s.CachedRuns)
	fmt.Fprintf(&b, "  Oscillations  : %d (A -> B -> A state ping-pongs caught)\n", s.Oscillations)
	fmt.Fprintf(&b, "  Stagnations   : %d\n", s.Stagnations)
	fmt.Fprintf(&b, "  Smart Reads   : %d unchanged, %d delta diffs, %d outlines\n", s.UnchangedReads, s.DeltaReads, s.OutlineReads)

	b.WriteString("\nEstimated Input Cost Saved:\n")
	for _, r := range tokens.DefaultRates {
		usd := tokens.EstimateCostUSD(s.TotalSavedTok, r.InputPerMillion)
		fmt.Fprintf(&b, "  %-30s ($%.2f/1M): $%.4f\n", r.Name, r.InputPerMillion, usd)
	}

	// Top commands/files by tokens saved.
	type agg struct {
		key   string
		runs  int
		raw   int
		saved int
	}
	byKey := make(map[string]*agg)
	for _, ev := range st.Events {
		a, ok := byKey[ev.Key]
		if !ok {
			a = &agg{key: ev.Key}
			byKey[ev.Key] = a
		}
		a.runs++
		a.raw += ev.RawTokens
		a.saved += ev.SavedTokens
	}
	list := make([]*agg, 0, len(byKey))
	for _, a := range byKey {
		list = append(list, a)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].saved > list[j].saved })

	b.WriteString("\nTop Targets by Tokens Saved:\n")
	limit := 8
	if len(list) < limit {
		limit = len(list)
	}
	for i := 0; i < limit; i++ {
		a := list[i]
		pct := tokens.SavingsPercent(a.raw, a.raw-a.saved)
		fmt.Fprintf(&b, "  %-32s  %2dx  saved %7s / %7s (-%.1f%%)\n",
			truncate(a.key, 32), a.runs, tokens.FormatCount(a.saved), tokens.FormatCount(a.raw), pct)
	}
	return b.String()
}

// RenderHTML generates a self-contained, zero-dependency dark-mode HTML efficiency dashboard.
func RenderHTML(st *store.SessionState) string {
	s := ComputeSummary(st)
	var rows strings.Builder
	maxTok := 1
	for _, ev := range st.Events {
		if ev.RawTokens > maxTok {
			maxTok = ev.RawTokens
		}
	}

	// Build inline SVG grouped bar chart of raw vs emitted tokens per turn (last 30 events).
	chartEvents := st.Events
	if len(chartEvents) > 30 {
		chartEvents = chartEvents[len(chartEvents)-30:]
	}
	svgW := 760
	svgH := 190
	barAreaH := 145
	var svgBars strings.Builder
	if len(chartEvents) > 0 {
		slotW := float64(svgW-40) / float64(len(chartEvents))
		barW := slotW * 0.36
		if barW > 18 {
			barW = 18
		}
		for i, ev := range chartEvents {
			x := 24.0 + float64(i)*slotW
			rawH := (float64(ev.RawTokens) / float64(maxTok)) * float64(barAreaH)
			emitH := (float64(ev.EmittedTokens) / float64(maxTok)) * float64(barAreaH)
			if rawH < 2 && ev.RawTokens > 0 {
				rawH = 2
			}
			if emitH < 2 && ev.EmittedTokens > 0 {
				emitH = 2
			}
			fmt.Fprintf(&svgBars,
				`<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="2" fill="#475569"><title>#%d %s raw: %d tok</title></rect>`,
				x, float64(barAreaH+15)-rawH, barW, rawH, ev.Seq, html.EscapeString(ev.Key), ev.RawTokens)
			fmt.Fprintf(&svgBars,
				`<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="2" fill="#10b981"><title>#%d %s emitted: %d tok</title></rect>`,
				x+barW+2, float64(barAreaH+15)-emitH, barW, emitH, ev.Seq, html.EscapeString(ev.Key), ev.EmittedTokens)
			fmt.Fprintf(&svgBars,
				`<text x="%.1f" y="%d" fill="#94a3b8" font-size="10" text-anchor="middle">#%d</text>`,
				x+barW, svgH-8, ev.Seq)
		}
	}

	for _, ev := range st.Events {
		pct := tokens.SavingsPercent(ev.RawTokens, ev.EmittedTokens)
		flagBadges := ""
		for _, fl := range ev.Flags {
			cls := "badge"
			if fl == "oscillation" || fl == "stagnation" || fl == "noop" {
				cls = "badge warn"
			}
			flagBadges += fmt.Sprintf(`<span class="%s">%s</span> `, cls, html.EscapeString(fl))
		}
		fmt.Fprintf(&rows, `<tr>
<td>#%d</td>
<td><span class="kind">%s</span></td>
<td class="mono">%s</td>
<td class="num">%s</td>
<td class="num green">%s</td>
<td class="num"><strong>-%.1f%%</strong></td>
<td>%s</td>
</tr>`,
			ev.Seq, html.EscapeString(ev.Kind), html.EscapeString(ev.Key),
			tokens.FormatCount(ev.RawTokens), tokens.FormatCount(ev.EmittedTokens),
			pct, flagBadges)
	}

	stdUSD := tokens.EstimateCostUSD(s.TotalSavedTok, 3.00)
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>noecho Efficiency Report — %s</title>
<style>
  :root { --bg:#0b1120; --card:#111827; --border:#1f2937; --text:#e2e8f0; --muted:#94a3b8; --green:#10b981; --amber:#f59e0b; --accent:#38bdf8; }
  * { box-sizing:border-box; }
  body { margin:0; padding:32px; background:var(--bg); color:var(--text); font-family:ui-sans-serif,system-ui,-apple-system,sans-serif; }
  .wrap { max-width:980px; margin:0 auto; }
  h1 { margin:0 0 6px; font-size:24px; letter-spacing:-0.02em; }
  .sub { color:var(--muted); font-size:13px; margin-bottom:24px; font-family:ui-monospace,monospace; }
  .grid { display:grid; grid-template-columns:repeat(auto-fit,minmax(190px,1fr)); gap:14px; margin-bottom:22px; }
  .card { background:var(--card); border:1px solid var(--border); border-radius:12px; padding:16px 18px; }
  .label { color:var(--muted); font-size:12px; text-transform:uppercase; letter-spacing:0.06em; }
  .val { font-size:28px; font-weight:700; margin-top:6px; }
  .val.green { color:var(--green); }
  .val.amber { color:var(--amber); }
  .subval { color:var(--muted); font-size:12px; margin-top:4px; }
  .section { background:var(--card); border:1px solid var(--border); border-radius:12px; padding:18px 20px; margin-bottom:20px; }
  .section h2 { margin:0 0 12px; font-size:15px; color:#cbd5e1; }
  table { width:100%%; border-collapse:collapse; font-size:13px; }
  th { text-align:left; color:var(--muted); font-weight:600; border-bottom:1px solid var(--border); padding:8px; }
  td { border-bottom:1px solid #1e293b; padding:8px; vertical-align:middle; }
  .num { text-align:right; font-variant-numeric:tabular-nums; }
  .mono { font-family:ui-monospace,monospace; font-size:12px; }
  .green { color:var(--green); }
  .kind { background:#1e293b; color:var(--accent); padding:2px 7px; border-radius:6px; font-size:11px; font-family:ui-monospace,monospace; }
  .badge { background:#064e3b; color:#6ee7b7; padding:2px 7px; border-radius:999px; font-size:11px; font-family:ui-monospace,monospace; }
  .badge.warn { background:#451a03; color:#fbbf24; }
  .legend { display:flex; gap:16px; font-size:12px; color:var(--muted); margin-bottom:8px; }
  .dot { display:inline-block; width:10px; height:10px; border-radius:2px; margin-right:5px; vertical-align:middle; }
</style>
</head>
<body>
<div class="wrap">
  <h1>noecho Session Efficiency Report</h1>
  <div class="sub">session=%s &middot; workspace=%s</div>
  <div class="grid">
    <div class="card"><div class="label">Tokens Saved</div><div class="val green">-%0.1f%%</div><div class="subval">%s of %s raw tokens eliminated</div></div>
    <div class="card"><div class="label">Est. Cost Saved</div><div class="val green">$%.4f</div><div class="subval">@ $3.00 / 1M input tokens</div></div>
    <div class="card"><div class="label">Anti-Thrash Catches</div><div class="val amber">%d</div><div class="subval">%d no-ops &middot; %d oscillations &middot; %d stagnations</div></div>
    <div class="card"><div class="label">Smart File Reads</div><div class="val">%d</div><div class="subval">%d unchanged &middot; %d delta &middot; %d outline</div></div>
  </div>
  <div class="section">
    <h2>Raw vs. Emitted Tokens per Turn</h2>
    <div class="legend"><span><span class="dot" style="background:#475569"></span>Raw Output Tokens</span><span><span class="dot" style="background:#10b981"></span>noecho Emitted Tokens</span></div>
    <svg viewBox="0 0 %d %d" width="100%%" height="190" role="img" aria-label="Token savings chart">%s</svg>
  </div>
  <div class="section">
    <h2>Event Ledger (%d events)</h2>
    <table>
      <thead><tr><th>Turn</th><th>Kind</th><th>Target</th><th class="num">Raw</th><th class="num">Emitted</th><th class="num">Saved</th><th>Signals</th></tr></thead>
      <tbody>%s</tbody>
    </table>
  </div>
</div>
</body>
</html>`,
		html.EscapeString(s.SessionID),
		html.EscapeString(s.SessionID),
		html.EscapeString(s.Workspace),
		s.SavingsPct,
		tokens.FormatCount(s.TotalSavedTok),
		tokens.FormatCount(s.TotalRawTok),
		stdUSD,
		s.NoOpsCaught+s.Oscillations+s.Stagnations,
		s.NoOpsCaught, s.Oscillations, s.Stagnations,
		s.UnchangedReads+s.DeltaReads+s.OutlineReads,
		s.UnchangedReads, s.DeltaReads, s.OutlineReads,
		svgW, svgH, svgBars.String(),
		s.TotalEvents,
		rows.String(),
	)
}

func asciiBar(pct float64, width int) string {
	filled := int((pct / 100.0) * float64(width))
	if filled < 0 {
		filled = 0
	}
	if filled > width {
		filled = width
	}
	return "[" + strings.Repeat("#", filled) + strings.Repeat("-", width-filled) + "]"
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}
