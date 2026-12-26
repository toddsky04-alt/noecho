<div align="center">

# NoEcho: Append-Only 시맨틱 델타를 통한 코딩 에이전트의 이차 에코 증폭 및 스래싱 루프 제거

**AI 코딩 에이전트(CLI & MCP)를 위한 의존성 0개의 상태 기반 시맨틱 델타 엔진 & Flake-Aware 안티-스래싱 회로 차단기**

[![Research Paper (PDF)](https://img.shields.io/badge/Paper-PDF%20(10%20Pages)-b31b1b?style=for-the-badge&logo=adobeacrobatreader&logoColor=white)](paper/noecho_paper.pdf)
[![arXiv Bundle](https://img.shields.io/badge/arXiv--Ready-LaTeX%20Bundle-0072B2?style=for-the-badge&logo=latex&logoColor=white)](paper/arxiv_bundle.tar.gz)
[![CI](https://img.shields.io/github/actions/workflow/status/toddsky04-alt/noecho/ci.yml?style=for-the-badge&label=CI)](https://github.com/toddsky04-alt/noecho/actions/workflows/ci.yml)
[![Release](https://img.shields.io/badge/Release-v0.4.0-009E73?style=for-the-badge)](https://github.com/toddsky04-alt/noecho/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-334155?style=for-the-badge)](LICENSE)

[**영문 논문 PDF (10쪽)**](paper/noecho_paper.pdf) · [**한국어 논문 요약 & arXiv 가이드**](paper/PAPER.ko.md) · [**LaTeX 원고**](paper/main.tex) · [**arXiv 번들**](paper/arxiv_bundle.tar.gz) · [**English README**](README.md)

*시리즈 후속 2호 연구:* [**AtomPatch**](https://github.com/toddsky04-alt/atompatch) — *사전 AST & 크로스파일 의존성 검증을 갖춘 원자적 트랜잭션 코드 패치 엔진*

</div>

---

## 연구 논문 및 5대 재현 실험 요약 (`v0.4.0`)

> **논문 제목:** *NoEcho: Eliminating Quadratic Echo Amplification and Thrashing Loops in Coding Agents via Append-Only Semantic Deltas*  
> **핵심 증명:** 기존 무상태(stateless) 출력 압축기는 반복 테스트의 이차 에코 증폭($\Theta(bN^2/k)$ 방출, $\Theta(bN^3/k^2)$ 어텐션 부하)을 근본적으로 해소하지 못하며, 과거 대화를 잘라내는 프록시(`HistoryTrim`)는 상용 프리픽스 KV 프롬프트 캐시를 파괴해 **오히려 Raw 실행보다 API 비용을 최대 +33.5% 증가시키는 역설**을 발생시킵니다. **NoEcho**는 과거 대화 프리픽스를 전혀 건드리지 않는 **엄격한 Append-Only 전방 시맨틱 델타**와 **Flake-Aware 안티-스래싱 회로 차단기**로 이 문제를 근본 해결합니다.

| 연구 항목 | 범위 | 실측 검증 결과 (`eval/results/benchmark_results.json`) |
|---|---|---|
| **이론 (정리 1~4)** | 수학적 증명 | 이차 에코·삼차 어텐션 법칙, 전방 델타 점근 선형화, 2계층 KV-Cache 프리픽스 우월성, **Flake-Aware 순환 건전성(정리 4)** 증명 |
| **Study 1** | 점근 스케일링 ($N \le 64, b \le 50$) | 방출 토큰 **-97.2% ~ -98.4%**, 누적 어텐션 **-95.9% ~ -97.7%**, Anthropic 캐시 API 비용 **11.2배~43.1배 절감** (캐시 히트율 95.5%) |
| **Study 2** | 6개 생태계 라이브 실행 & 절제 실험 | 실제 `pytest`/`go test` 포함 평균 **-69.9%** 절감 (95% CI: `[59.4%, 80.5%]`), Anthropic 비용 **-45.6%**. ANSI 정리 단독 효과는 **0.9%**에 불과 |
| **Study 3** | 60 결정론 + 10 Flaky 스트레스 | 결정론적 스래싱 **Precision/Recall/F1 100.0%, FPR 0.0%**. Flaky 스트레스 오탐 하드 진동 **5/10 → 0/10**, 비차단 `FLAKE_SUSPECT` **5/10** 정확 분류 |
| **Study 4** | 무손실 복원 & 6종 파서 정확도 | **49/49 (100.0%)** 무손실 드릴다운 복원, **6개 파서 전원 100.0% F1**(`generic` 80%→100% 개선), 핵심 델타 커널 **30.3 µs/op** |
| **Study 5** | 폐루프 30태스크 + ±15% 토크나이저 | 평균 턴 **-28.0%**, 방출 토큰 **-88.0%**, Anthropic 비용 **-79.2% (4.8배)**, 낭비 스래싱 턴 **-68.2%**, 60k 예산 완료율 **76.7% → 100.0%** |

<p align="center">
  <img src="paper/figures/fig_scaling.png" alt="Study 1 스케일링 그래프" width="94%" />
  <img src="paper/figures/fig_kvcache_cost.png" alt="Study 1 KV-Cache 3사 비용 비교" width="94%" />
  <img src="paper/figures/fig_policy_sensitivity.png" alt="Study 3-5 자기 피드백 진화 및 30태스크 정책 시뮬레이션" width="94%" />
</p>

---

## 빠른 시작 & 논문 원커맨드 재현

```bash
git clone https://github.com/toddsky04-alt/noecho.git
cd noecho

# 1) 빌드 및 5턴 데모 실행 (Go 1.24+, 외부 의존성 0개)
make build
./bin/noecho demo

# 2) 원커맨드 MCP & 스킬 설정 생성 (Claude Code / Cursor / Codex / Antigravity)
./bin/noecho init --write

# 3) 실전 명령 래핑, 상태 기반 git diff, 델타 파일 읽기, 로그 감사
./bin/noecho run --cache-noop -- pytest -q
./bin/noecho diff
./bin/noecho read --outline internal/delta/diff.go
./bin/noecho audit --html audit-report.html examples/

# 4) 논문 전체 실험(Study 1~5) + 벡터 그래프 + PDF + arXiv 번들 원커맨드 재현
make paper
```

---

## 인용 (BibTeX)

```bibtex
@article{noecho2026,
  title   = {NoEcho: Eliminating Quadratic Echo Amplification and Thrashing Loops in Coding Agents via Append-Only Semantic Deltas},
  author  = {{toddsky04-alt (NoEcho Research)}},
  year    = {2026},
  month   = {December},
  note    = {Software and reproducible evaluation suite available at \url{https://github.com/toddsky04-alt/noecho}},
  url     = {https://github.com/toddsky04-alt/noecho}
}
```

## 라이선스

MIT License ([LICENSE](LICENSE))
