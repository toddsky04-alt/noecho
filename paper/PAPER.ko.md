# NoEcho 연구 논문 요약 및 arXiv 게재 가이드

* **영문 논문 원고 (2단 학회 포맷 LaTeX):** [`paper/main.tex`](main.tex)
* **검증된 참고문헌 (BibTeX):** [`paper/references.bib`](references.bib)
* **컴파일된 최종 PDF (9페이지):** [`paper/noecho_paper.pdf`](noecho_paper.pdf)
* **arXiv 제출용 소스 번들:** [`paper/arxiv_bundle.tar.gz`](arxiv_bundle.tar.gz)
* **100% 재현 가능한 실험 하네스:** `go run ./cmd/noecho-bench --out eval/results`

---

## 논문 제목
**NoEcho: Eliminating Quadratic Echo Amplification and Thrashing Loops in Coding Agents via Append-Only Semantic Deltas**  
*(NoEcho: Append-Only 시맨틱 델타를 통한 코딩 에이전트의 이차 에코 증폭 및 스래싱 루프 제거)*

---

## 핵심 학술 기여 (4가지)

### 1. 이론적 정식화 및 증명 (Section 2)
* **정리 1 (Quadratic Echo & Cubic Attention Amplification Law):** 초기 실패 테스트가 $N$개, 트레이스백 크기가 $b$ 토큰이고 턴당 $k$개씩 수정하는 $T = \lceil N/k \rceil$ 턴 루프에서:
  * 단순 raw 출력은 누적 방출 토큰이 $\Theta(bN^2/k)$, 누적 어텐션 입력 토큰이 $\Theta(bN^3/k^2)$로 폭발합니다.
  * 기존 **무상태(stateless) CLI 압축기**는 상수배 $\alpha$만 줄일 뿐 동일한 이차/삼차 점근 스케일링을 벗어나지 못합니다.
* **정리 2 (Forward Semantic Delta 선형화):** 각 트레이스백을 최초 발생(또는 내용 변경) 시 단 1회만 방출하고 미변경 항목을 1줄 핸들로 접으면 지배항이 $O(bN^2/k) \to O(bN)$으로 **점근적으로 선형화**됩니다.
* **정리 3 (Two-Tier KV-Cache Prefix-Stability Dominance):** 상용 프롬프트 캐싱 가격 모델(Anthropic $1.25\times$ write / $0.10\times$ read, OpenAI $0.50\times$ read, Gemini $0.25\times$ read)에서 과거 대화 히스토리를 수정/잘라내는 프록시(`HistoryTrim`)는 잔여 히스토리 비율이 $H_t / L_{t-1} > r_c / w_c$ (Anthropic 기준 **단 8% 초과**)일 때 **오히려 압축을 안 한 Raw보다 API 비용이 더 비싸지는 역설(Negative ROI)**이 발생함을 증명했습니다. `NoEcho`는 과거 메시지를 절대 수정하지 않는 **엄격한 Append-Only 전방 델타**로 100% 프리픽스 캐시 안정성과 최소 토큰량을 동시에 달성합니다.

### 2. 시스템 아키텍처 (Section 3)
* 외부 의존성 0개 Go 정적 바이너리 (3.2–3.5 MB), 핵심 델타 연산 **30.3 µs/op**
* 휘발성 토큰(타임스탬프, 메모리 주소 `0x...`, UUID, 실행 시간) 제거 정규화 + 6종 시맨틱 파서 + 충돌 없는 세션 전역 무손실 드릴다운 스토어(`r<seq>-e<i>`)
* Git/파일시스템 지문 기반 **안티-스래싱 회로 차단기** (`NO-OP`, 주기-$p$ 상태 진동 `A→B→A`, 리아푸노프 정체, 수정 파일 인과 매핑 `[CAUSAL: edited]`)
* 델타 파일 리더(미변경 1줄 증명, 줄번호 LCS diff, Go AST/멀티언어 아웃라인), 락파일·생성코드 접기 `noecho diff`, 오프라인 세션 감사기 `noecho audit`, 6-도구 MCP 서버

### 3. 4개 재현 실험 결과 (Section 4)
* **Study 1 (점근 스케일링 & 3사 KV-Cache 비용):** $N=64, b=50$에서 방출 토큰 **-98.4%**, 누적 어텐션 **-97.7%**, Anthropic 캐시 비용 **43.1배 절감** (\$13.61 → \$0.32, 캐시 히트율 95.5%). `HistoryTrim`은 $N=16$에서 캐시 히트율이 82.1%→26.2%로 붕괴하며 Raw 대비 **+33.5% 비용 증가**를 실증.
* **Study 2 (실제 `pytest`/`go test` 라이브 실행 + 6단계 컴포넌트 절제 실험):** 6개 생태계 평균 방출 토큰 **-69.9%** (95% CI: `[59.4%, 80.5%]`), Anthropic 캐시 비용 **-45.6%**. 절제 실험에서 단순 ANSI 정리만으로는 0.9% 절감에 그치며, 시맨틱 델타(+29.5%p)와 상태 기반 `git diff`(+35.3%p)가 핵심 동력임을 입증.
* **Study 3 (안티-스래싱 탐지 정확도 + Flaky 테스트 스트레스 테스트):** 결정론적 60개 궤적에서 **Precision 100.0%, Recall 100.0%, F1 100.0%, FPR 0.0%**. 나아가 비결정론적 Flaky 테스트 10개 궤적에 대한 적대적 스트레스 테스트에서 **5/10 오탐 한계**를 정직하게 계량화하고 해결 방안을 제시.
* **Study 4 (자기 피드백 버그 발견 및 무손실 검증):** 최초 벤치마크 실행 시 폴리글랏 다중 명령 세션에서 드릴 ID 충돌 버그(복원률 82.2%)를 자체 하네스로 발견·수정하여 최종 **49/49 (100.0%) 무손실 복원** 달성.

---

## arXiv / 학회 게재 절차 (바로 제출 가능)

### Step 1. 저자 정보 입력
[`paper/main.tex`](main.tex) 상단의 `\author{...}` 블록에 본인 영문 이름, 소속(또는 Independent Researcher), 이메일을 입력합니다.

```bash
# 수정 후 PDF 및 제출 번들 재빌드
make paper
```

### Step 2. arXiv 업로드 (`cs.SE` 주 카테고리 + `cs.AI` 교차 등록 추천)
1. [https://arxiv.org/submit](https://arxiv.org/submit) 로그인 → **Start New Submission**
2. 카테고리 선택: **Primary: `cs.SE` (Software Engineering)**, **Cross-list: `cs.AI` (Artificial Intelligence)** (또는 `cs.CL`)
3. 파일 업로드: `paper/arxiv_bundle.tar.gz` 업로드 (번들 안에 `main.tex`, `main.bbl`, `references.bib`, `figures/*.pdf`가 모두 포함되어 arXiv TeX 컴파일러에서 바로 빌드됩니다)
4. 라이선스 선택: **CC BY 4.0** 또는 **arXiv non-exclusive license**
5. 프리뷰 PDF 확인 후 제출 완료!

### 추천 학회 / 워크숍 투고 트랙
* **ICSE / FSE / ASE** — Tool Demonstrations / NIER (New Ideas and Emerging Results) 트랙
* **NeurIPS / ICLR / ICML** — Agentic Systems / Efficient LLM Inference 워크숍
* **ACL / EMNLP** — System Demonstrations 트랙

---

## 다음 연구 시리즈 제안 (AI 에이전트 자기 개선 연구실 로드맵)
`NoEcho`를 1호 논문으로 삼아, AI 코딩 에이전트의 나머지 핵심 단점을 하나씩 이론·도구·논문으로 정복할 수 있습니다:

1. **Paper #1 (`NoEcho` — 완료):** 출력 에코 증폭 & 루프 스래싱 제거 (ACI 전방 델타 엔진)
2. **Paper #2 (`EditGuard` / 구조적 패치 검증기):** 에이전트의 *환각된 줄번호·컨텍스트 불일치 편집 실패(Edit Failure)*와 *심볼 참조 깨짐*을 AST/LSP 사전 검증으로 차단하는 트랜잭션형 패치 레이어
3. **Paper #3 (`MemGraph` / 장기 세션 결정 메모리):** 세션이 길어질수록 잊어버리는 *아키텍처 불변조건(Invariant)*과 *실패한 가설(Negative Knowledge)*을 지식 그래프로 압축·회상해 같은 실수를 영구 방지
4. **Paper #4 (`SpecProbe` / 자기-반증 테스트 생성기):** 에이전트가 자신이 짠 코드에 편향된 느슨한 테스트만 쓰는 단점을 해결하기 위해, 코드 변경 diff로부터 경계조건·반례(property-based counterexample)를 자동 역공격하는 자기 검증 루프
