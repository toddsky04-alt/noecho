# NoEcho Empirical Benchmark Summary

Generated: `2026-12-26T21:09:31Z` (go version go1.24.3 linux/amd64)

## Study 1: Scaling & Two-Tier KV-Cache Cost (b=25 lines/traceback)

| N | Turns | Strategy | Emitted Tok | Cum. Input Tok | Emit Saved | Anth. Cached USD | Cache Hit % |
|---:|---:|---|---:|---:|---:|---:|---:|
| 4 | 2 | raw | 6187 | 18471 | 0.0% | $0.04193 | 42.9% |
| 4 | 2 | stateless | 4295 | 15650 | 30.6% | $0.03455 | 44.7% |
| 4 | 2 | history_trim | 6187 | 18471 | 0.0% | $0.04193 | 42.9% |
| 4 | 2 | noecho | 2653 | 13631 | 57.1% | $0.02828 | 48.5% |
| 8 | 4 | raw | 17910 | 69080 | 0.0% | $0.09880 | 67.2% |
| 8 | 4 | stateless | 13929 | 59296 | 22.2% | $0.08213 | 68.5% |
| 8 | 4 | history_trim | 17910 | 51199 | 0.0% | $0.12780 | 36.4% |
| 8 | 4 | noecho | 4568 | 34518 | 74.5% | $0.04240 | 73.1% |
| 16 | 8 | raw | 57972 | 353996 | 0.0% | $0.32497 | 82.1% |
| 16 | 8 | stateless | 49213 | 315995 | 15.1% | $0.28335 | 82.7% |
| 16 | 8 | history_trim | 57972 | 152466 | 0.0% | $0.43382 | 26.2% |
| 16 | 8 | noecho | 6538 | 81636 | 88.7% | $0.06581 | 85.3% |
| 32 | 16 | raw | 204568 | 2269648 | 0.0% | $1.41039 | 90.7% |
| 32 | 16 | stateless | 183848 | 2104989 | 10.1% | $1.28951 | 90.9% |
| 32 | 16 | history_trim | 204568 | 498263 | 0.0% | $1.58309 | 16.6% |
| 32 | 16 | noecho | 10866 | 216032 | 94.7% | $0.12603 | 91.8% |
| 64 | 32 | raw | 763600 | 16371568 | 0.0% | $7.57956 | 95.3% |
| 64 | 32 | stateless | 709377 | 15568809 | 7.1% | $7.15167 | 95.4% |
| 64 | 32 | history_trim | 763600 | 1762818 | 0.0% | $6.03025 | 9.5% |
| 64 | 32 | noecho | 21058 | 674072 | 97.2% | $0.30854 | 95.4% |

## Study 2: Multi-Language Real-World Ablation

| Scenario | Live | Turns | Raw Tok | Full noecho Tok | Saved % | Anth. Cost Saved |
|---|:---:|---:|---:|---:|---:|---:|
| Python / pytest (Live) | true | 12 | 13805 | 3978 | **71.2%** | 45.1% |
| Go / go test (Live) | true | 11 | 7414 | 3077 | **58.5%** | 27.8% |
| TypeScript / tsc + Jest | false | 11 | 12757 | 4442 | **65.2%** | 39.8% |
| Rust / cargo test + check | false | 10 | 9556 | 3426 | **64.2%** | 34.7% |
| Polyglot Service (lint + test + diff) | false | 11 | 20627 | 5570 | **73.0%** | 50.3% |
| Long-Horizon 14-Turn Refactor | false | 14 | 58476 | 7301 | **87.5%** | 76.0% |

Macro Mean Savings: **69.9%** (95% CI: [59.4%, 80.5%]), Cumulative Context Saved: **37.7%**, Anthropic Cached Cost Saved: **45.6%**

## Study 3: Anti-Thrash Circuit Breaker (60 Deterministic + 10 Flaky Stress)

| Detector | TP | FP | TN | FN | Precision | Recall | F1 | FPR |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| No-Op Re-run | 10 | 0 | 50 | 0 | 100.0% | 100.0% | 100.0% | 0.0% |
| State Oscillation (A->B->A) | 20 | 0 | 40 | 0 | 100.0% | 100.0% | 100.0% | 0.0% |
| Lyapunov Stagnation | 10 | 0 | 50 | 0 | 100.0% | 100.0% | 100.0% | 0.0% |
| Overall Any-Thrash | 40 | 0 | 20 | 0 | 100.0% | 100.0% | 100.0% | 0.0% |

Flaky-Test Stress (10 trajectories): false oscillations = **0/10**, false stagnations = **0/10**, advisory `FLAKE_SUSPECT` raised = **5/10**

## Study 4: Lossless Recoverability & Parser Fidelity

- Lossless drill-down recoverability: **49 / 49 (100.0%)**
- Parser `pytest`: P=100.0%, R=100.0%, F1=100.0%
- Parser `gotest`: P=100.0%, R=100.0%, F1=100.0%
- Parser `jest/vitest`: P=100.0%, R=100.0%, F1=100.0%
- Parser `cargo`: P=100.0%, R=100.0%, F1=100.0%
- Parser `compiler/lint`: P=100.0%, R=100.0%, F1=100.0%
- Parser `generic`: P=100.0%, R=100.0%, F1=100.0%

## Study 5: Closed-Loop Policy Simulation (30 Tasks) & Tokenizer Sensitivity

| Agent | Mean Turns | Mean Emitted Tok | Mean Anth. USD | Wasted Thrash Turns | <=60k Completion |
|---|---:|---:|---:|---:|---:|
| Baseline (Raw Append-Only) | 14.90 | 35626 | $0.3016 | 261 | **76.7%** |
| NoEcho (Delta + Anti-Thrash) | 10.73 | 4279 | $0.0626 | 83 | **100.0%** |
