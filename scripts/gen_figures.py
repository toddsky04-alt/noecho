#!/usr/bin/env python3
"""Generate publication-quality vector PDF and PNG figures from eval/results/benchmark_results.json."""

import json
import os
import sys
import numpy as np
import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt

# Publication typography & Okabe-Ito colorblind-safe palette
plt.rcParams.update({
    "font.family": "serif",
    "font.serif": ["DejaVu Serif", "Times New Roman"],
    "font.size": 9.5,
    "axes.titlesize": 10.5,
    "axes.titleweight": "bold",
    "axes.labelsize": 9.5,
    "xtick.labelsize": 8.5,
    "ytick.labelsize": 8.5,
    "legend.fontsize": 8.2,
    "axes.spines.top": False,
    "axes.spines.right": False,
    "axes.grid": True,
    "grid.alpha": 0.25,
    "grid.linestyle": "--",
    "figure.dpi": 300,
    "savefig.bbox": "tight",
    "savefig.pad_inches": 0.06,
})

COLORS = {
    "raw": "#475569",          # slate gray
    "stateless": "#0072B2",    # blue
    "history_trim": "#D55E00", # vermilion / red-orange
    "noecho": "#009E73",       # bluish green
}
LABELS = {
    "raw": "Raw (Append-Only)",
    "stateless": "Stateless Compressor",
    "history_trim": "History-Trim Proxy",
    "noecho": "NoEcho (Stateful Delta)",
}
MARKERS = {
    "raw": "o",
    "stateless": "s",
    "history_trim": "^",
    "noecho": "D",
}


def load_data(path):
    with open(path, "r", encoding="utf-8") as f:
        return json.load(f)


def save_fig(fig, out_dir, name):
    fig.savefig(os.path.join(out_dir, f"{name}.pdf"))
    fig.savefig(os.path.join(out_dir, f"{name}.png"), dpi=220)
    plt.close(fig)


def plot_scaling(data, out_dir):
    rows = [r for r in data["study1_scaling"]["rows"] if r["traceback_lines"] == 25]
    ns = [r["initial_failures"] for r in rows]

    fig, (ax1, ax2) = plt.subplots(1, 2, figsize=(7.2, 2.95))

    for strat in ["raw", "stateless", "history_trim", "noecho"]:
        emitted = []
        cum = []
        for r in rows:
            sm = next(s for s in r["strategies"] if s["strategy"] == strat)
            emitted.append(sm["emitted_tokens"] / 1000.0)
            cum.append(sm["cumulative_input_tokens"] / 1000.0)
        ls = "--" if strat == "history_trim" else "-"
        lw = 2.2 if strat == "noecho" else 1.5
        if strat != "history_trim":  # history_trim has identical emitted tokens to raw
            ax1.plot(ns, emitted, marker=MARKERS[strat], color=COLORS[strat],
                     label=LABELS[strat], linewidth=lw, linestyle=ls, markersize=5)
        ax2.plot(ns, cum, marker=MARKERS[strat], color=COLORS[strat],
                 label=LABELS[strat], linewidth=lw, linestyle=ls, markersize=5)

    ax1.set_title("(a) Emitted Tool Tokens (b=25 lines)", pad=8)
    ax1.set_xlabel("Initial Failing Tests (N)")
    ax1.set_ylabel("Total Emitted Tokens (k)")
    ax1.set_xticks(ns)

    # Annotate N=64 reduction
    r64 = rows[-1]
    raw64 = next(s for s in r64["strategies"] if s["strategy"] == "raw")["emitted_tokens"] / 1000.0
    ne64 = next(s for s in r64["strategies"] if s["strategy"] == "noecho")["emitted_tokens"] / 1000.0
    pct64 = next(s for s in r64["strategies"] if s["strategy"] == "noecho")["emitted_savings_pct"]
    ax1.annotate(
        f"-{pct64:.1f}%\n({ne64:.1f}k vs {raw64:.0f}k)",
        xy=(64, ne64), xytext=(37, raw64 * 0.38),
        arrowprops=dict(arrowstyle="->", color=COLORS["noecho"], lw=1.2),
        fontsize=8, fontweight="bold", color=COLORS["noecho"],
        bbox=dict(boxstyle="round,pad=0.25", fc="#ecfdf5", ec=COLORS["noecho"], lw=0.8),
    )

    ax2.set_title("(b) Cumulative Attention Load (Log Scale)", pad=8)
    ax2.set_xlabel("Initial Failing Tests (N)")
    ax2.set_ylabel("Cumulative Input Tokens (k)")
    ax2.set_yscale("log")
    ax2.set_xticks(ns)

    handles, labels = ax2.get_legend_handles_labels()
    fig.legend(handles, labels, loc="upper center", bbox_to_anchor=(0.5, 1.07),
               ncol=4, frameon=True, framealpha=0.95, fontsize=8.0, columnspacing=1.0)
    fig.tight_layout(w_pad=1.6)
    save_fig(fig, out_dir, "fig_scaling")


def plot_kvcache_cost(data, out_dir):
    rows = [r for r in data["study1_scaling"]["rows"] if r["traceback_lines"] == 25]
    ns = [r["initial_failures"] for r in rows]

    fig, (ax1, ax2) = plt.subplots(1, 2, figsize=(7.2, 3.05))

    # Panel (a): Anthropic two-tier cached cost vs N (log y)
    for strat in ["raw", "stateless", "history_trim", "noecho"]:
        costs = []
        for r in rows:
            sm = next(s for s in r["strategies"] if s["strategy"] == strat)
            costs.append(sm["providers"][0]["cached_cost_usd"])
        ls = "--" if strat == "history_trim" else "-"
        lw = 2.2 if strat == "noecho" else 1.5
        ax1.plot(ns, costs, marker=MARKERS[strat], color=COLORS[strat],
                 label=LABELS[strat], linewidth=lw, linestyle=ls, markersize=5)

    # Highlight History-Trim negative ROI region (N=8..32)
    r16 = next(r for r in rows if r["initial_failures"] == 16)
    c_raw16 = next(s for s in r16["strategies"] if s["strategy"] == "raw")["providers"][0]["cached_cost_usd"]
    c_ht16 = next(s for s in r16["strategies"] if s["strategy"] == "history_trim")["providers"][0]["cached_cost_usd"]
    penalty = (c_ht16 - c_raw16) / c_raw16 * 100.0
    ax1.annotate(
        f"Cache break:\n+{penalty:.0f}% vs Raw",
        xy=(16, c_ht16), xytext=(17, c_ht16 * 5.2),
        arrowprops=dict(arrowstyle="->", color=COLORS["history_trim"], lw=1.1),
        fontsize=7.8, fontweight="bold", color=COLORS["history_trim"],
        bbox=dict(boxstyle="round,pad=0.22", fc="#fff7ed", ec=COLORS["history_trim"], lw=0.7),
    )

    ax1.set_title("(a) Anthropic Cached API Cost vs. N", pad=8)
    ax1.set_xlabel("Initial Failing Tests (N)")
    ax1.set_ylabel("Effective Session Cost (USD)")
    ax1.set_yscale("log")
    ax1.set_ylim(0.02, 16)
    ax1.set_xticks(ns)

    # Panel (b): Multi-provider comparison at N=32
    r32 = next(r for r in rows if r["initial_failures"] == 32)
    prov_names = ["Anthropic\n($3 / 0.1x)", "OpenAI\n($2.5 / 0.5x)", "Gemini\n($1.25 / 0.25x)"]
    x = np.arange(len(prov_names))
    w = 0.19
    strats = ["raw", "stateless", "history_trim", "noecho"]
    max_val = 0.0
    for idx, strat in enumerate(strats):
        sm = next(s for s in r32["strategies"] if s["strategy"] == strat)
        vals = [p["cached_cost_usd"] for p in sm["providers"]]
        max_val = max(max_val, max(vals))
        bars = ax2.bar(x + (idx - 1.5) * w, vals, width=w, color=COLORS[strat],
                       label=LABELS[strat], edgecolor="white", linewidth=0.5)
        if strat == "noecho":
            for b, v in zip(bars, vals):
                ax2.text(b.get_x() + b.get_width() / 2.0 + 0.03, v + 0.06, f"${v:.2f}",
                         ha="center", va="bottom", fontsize=6.8, fontweight="bold", color=COLORS["noecho"])

    ax2.set_title("(b) Multi-Provider Cost at N=32 (16 Turns)", pad=8)
    ax2.set_xticks(x)
    ax2.set_xticklabels(prov_names)
    ax2.set_ylabel("Effective Session Cost (USD)")
    ax2.set_ylim(0, max_val * 1.15)

    handles, labels = ax1.get_legend_handles_labels()
    fig.legend(handles, labels, loc="upper center", bbox_to_anchor=(0.5, 1.07),
               ncol=4, frameon=True, framealpha=0.95, fontsize=8.0, columnspacing=1.0)
    fig.tight_layout(w_pad=1.6)
    save_fig(fig, out_dir, "fig_kvcache_cost")


def plot_ablation(data, out_dir):
    scenarios = data["study2_ablation"]["scenarios"]
    stage_avgs = data["study2_ablation"]["summary"]["stage_averages_savings_pct"]

    fig, (ax1, ax2) = plt.subplots(1, 2, figsize=(7.3, 3.15))

    # Panel (a): Scenario Raw vs Full NoEcho
    short_names = [
        "Python\n(Live)",
        "Go\n(Live)",
        "TypeScript\ntsc+Jest",
        "Rust\nCargo",
        "Polyglot\nService",
        "14-Turn\nRefactor",
    ]
    raw_vals = [sc["stages"][0]["emitted_tokens"] / 1000.0 for sc in scenarios]
    full_vals = [sc["stages"][-1]["emitted_tokens"] / 1000.0 for sc in scenarios]
    pcts = [sc["stages"][-1]["savings_pct"] for sc in scenarios]

    y = np.arange(len(short_names))
    h = 0.36
    ax1.barh(y + h / 2, raw_vals, height=h, color=COLORS["raw"], label="Raw Tool Output")
    ax1.barh(y - h / 2, full_vals, height=h, color=COLORS["noecho"], label="Full NoEcho")
    for i, (rv, fv, pct) in enumerate(zip(raw_vals, full_vals, pcts)):
        ax1.text(rv + 1.0, i + 0.05, f"-{pct:.1f}%", va="center", ha="left",
                 fontsize=7.8, fontweight="bold", color=COLORS["noecho"])

    ax1.set_yticks(y)
    ax1.set_yticklabels(short_names, fontsize=8)
    ax1.invert_yaxis()
    ax1.set_xlabel("Total Session Emitted Tokens (k)")
    ax1.set_xlim(0, max(raw_vals) * 1.28)
    ax1.set_title("(a) Multi-Language Benchmarks", pad=8)
    ax1.legend(loc="upper right", frameon=True, framealpha=0.94, fontsize=7.6)

    # Panel (b): Cumulative 6-stage component ablation
    stage_order = [
        ("Raw", "Raw"),
        ("+Sanitizer", "+Sanit."),
        ("+SemanticDelta", "+Sem.\nDelta"),
        ("+DeltaReader", "+Delta\nRead"),
        ("+StatefulGitDiff", "+Git\nDiff"),
        ("+NoOpCache (Full)", "+No-Op\n(Full)"),
    ]
    xs = np.arange(len(stage_order))
    ys = [stage_avgs.get(k, 0.0) for k, _ in stage_order]
    bar_colors = ["#94a3b8", "#64748b", "#0072B2", "#56B4E9", "#E69F00", "#009E73"]
    bars = ax2.bar(xs, ys, color=bar_colors, width=0.62, edgecolor="white", linewidth=0.6)
    for b, v in zip(bars, ys):
        ax2.text(b.get_x() + b.get_width() / 2.0, v + 1.6, f"{v:.1f}%",
                 ha="center", va="bottom", fontsize=7.8, fontweight="bold")
    ax2.set_xticks(xs)
    ax2.set_xticklabels([lbl for _, lbl in stage_order], fontsize=7.8)
    ax2.set_ylabel("Mean Emitted Token Savings (%)")
    ax2.set_ylim(0, max(ys) + 13)
    ax2.set_title("(b) Cumulative Component Ablation")

    fig.tight_layout(w_pad=1.6)
    save_fig(fig, out_dir, "fig_ablation")


def plot_policy_sensitivity(data, out_dir):
    s3 = data["study3_antithrash"]
    s4 = data["study4_fidelity"]
    s5 = data["study5_policy_sensitivity"]

    fig, (ax1, ax2) = plt.subplots(1, 2, figsize=(7.3, 2.95))

    # Panel (a): Empirical Self-Feedback Progression (v0.2 -> v0.3 -> v0.4)
    gen_f1 = next((p["f1"] for p in s4["parsers"] if p["parser"] == "generic"), 100.0)
    flaky_clean_pct = (1.0 - s3["flaky_false_oscillations"] / float(s3["flaky_stress_trajectories"])) * 100.0
    metrics = ["Lossless\nDrill Rec.", "Generic\nParser F1", "Flaky-Stress\nSpecificity"]
    before = [82.2, 80.0, 50.0]
    after = [s4["recoverability_pct"], gen_f1, flaky_clean_pct]

    x = np.arange(len(metrics))
    w = 0.34
    b1 = ax1.bar(x - w / 2, before, width=w, color="#94a3b8", label="Pre-Feedback (v0.2/v0.3)")
    b2 = ax1.bar(x + w / 2, after, width=w, color=COLORS["noecho"], label="Post-Feedback (v0.4.0)")
    for b, v in zip(b1, before):
        ax1.text(b.get_x() + b.get_width() / 2.0, v + 1.5, f"{v:.1f}%", ha="center", va="bottom", fontsize=7.4, color="#475569")
    for b, v in zip(b2, after):
        ax1.text(b.get_x() + b.get_width() / 2.0, v + 1.5, f"{v:.1f}%", ha="center", va="bottom", fontsize=7.6, fontweight="bold", color=COLORS["noecho"])
    ax1.set_xticks(x)
    ax1.set_xticklabels(metrics, fontsize=8.0)
    ax1.set_ylim(0, 128)
    ax1.set_ylabel("Score (%)")
    ax1.set_title("(a) Self-Feedback System Evolution", pad=8)
    ax1.legend(loc="upper center", frameon=True, framealpha=0.94, fontsize=6.6, ncol=2, columnspacing=0.9, handlelength=1.2)

    # Panel (b): Study 5 Closed-Loop Policy Simulation (30 Tasks)
    base_p, ne_p = s5["policy_comparison"][0], s5["policy_comparison"][1]
    cats = ["Mean\nTurns", "Thrash Turns\n(30 Tasks)", "<=60k Budget\nCompletion (%)"]
    # Normalize each bar to % of max(base, ne) for clean side-by-side comparison, with raw values annotated!
    raw_b = [base_p["mean_turns"], float(base_p["thrash_turns_wasted"]), base_p["budget_60k_completion_pct"]]
    raw_n = [ne_p["mean_turns"], float(ne_p["thrash_turns_wasted"]), ne_p["budget_60k_completion_pct"]]
    lbl_b = [f"{base_p['mean_turns']:.1f}", f"{base_p['thrash_turns_wasted']}", f"{base_p['budget_60k_completion_pct']:.0f}%"]
    lbl_n = [f"{ne_p['mean_turns']:.1f}", f"{ne_p['thrash_turns_wasted']}", f"{ne_p['budget_60k_completion_pct']:.0f}%"]
    norm_b = [rb / max(rb, rn, 1e-6) * 100.0 for rb, rn in zip(raw_b, raw_n)]
    norm_n = [rn / max(rb, rn, 1e-6) * 100.0 for rb, rn in zip(raw_b, raw_n)]

    x2 = np.arange(len(cats))
    r1 = ax2.bar(x2 - w / 2, norm_b, width=w, color=COLORS["raw"], label="Baseline Agent")
    r2 = ax2.bar(x2 + w / 2, norm_n, width=w, color=COLORS["noecho"], label="NoEcho-Guided")
    for b, t in zip(r1, lbl_b):
        ax2.text(b.get_x() + b.get_width() / 2.0, b.get_height() + 2.0, t, ha="center", va="bottom", fontsize=7.6, color=COLORS["raw"])
    for b, t in zip(r2, lbl_n):
        ax2.text(b.get_x() + b.get_width() / 2.0, b.get_height() + 2.0, t, ha="center", va="bottom", fontsize=7.8, fontweight="bold", color=COLORS["noecho"])
    ax2.set_xticks(x2)
    ax2.set_xticklabels(cats, fontsize=7.8)
    ax2.set_ylim(0, 128)
    ax2.set_ylabel("Relative Scale (% of Max)")
    ax2.set_title("(b) Closed-Loop Policy Simulation (30 Tasks)", pad=8)
    ax2.legend(loc="upper center", frameon=True, framealpha=0.94, fontsize=6.8, ncol=2, columnspacing=1.0, handlelength=1.2)

    fig.tight_layout(w_pad=1.6)
    save_fig(fig, out_dir, "fig_policy_sensitivity")


def main():
    json_path = sys.argv[1] if len(sys.argv) > 1 else "eval/results/benchmark_results.json"
    out_dir = sys.argv[2] if len(sys.argv) > 2 else "paper/figures"
    os.makedirs(out_dir, exist_ok=True)
    data = load_data(json_path)
    plot_scaling(data, out_dir)
    plot_kvcache_cost(data, out_dir)
    plot_ablation(data, out_dir)
    plot_policy_sensitivity(data, out_dir)
    print(f"Generated publication vector figures in {out_dir}")


if __name__ == "__main__":
    main()
