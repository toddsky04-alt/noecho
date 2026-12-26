# NoEcho 연구 논문 요약 및 arXiv 게재 가이드 (v0.4.0 Research Edition)

* **영문 논문 원고 (2단 학회 포맷 LaTeX):** [`paper/main.tex`](main.tex)
* **검증된 참고문헌 (BibTeX, 15편):** [`paper/references.bib`](references.bib)
* **컴파일된 최종 PDF:** [`paper/noecho_paper.pdf`](noecho_paper.pdf)
* **arXiv 제출용 소스 번들:** [`paper/arxiv_bundle.tar.gz`](arxiv_bundle.tar.gz)
* **100% 재현 가능한 5-Study 평가 하네스:** `make paper` (`go run ./cmd/noecho-bench --out eval/results`)
* **시리즈 후속 2호 연구:** [AtomPatch (`toddsky04-alt/atompatch`)](https://github.com/toddsky04-alt/atompatch) — 트랜잭션형 코드 패치 & 사전 AST/크로스파일 의존성 검증 엔진

---

## 논문 제목
**NoEcho: Eliminating Quadratic Echo Amplification and Thrashing Loops in Coding Agents via Append-Only Semantic Deltas**  
*(NoEcho: Append-Only 시맨틱 델타를 통한 코딩 에이전트의 이차 에코 증폭 및 스래싱 루프 제거)*

---

## 핵심 학술 기여 (5가지)

### 1. 이론적 정식화 및 4대 정리 증명 (Section 2)
* **정리 1 (Quadratic Echo & Cubic Attention Amplification Law):** 초기 실패 테스트가 $N$개, 트레이스백 크기가 $b$ 토큰이고 턴당 $k$개씩 수정하는 $T = \lceil N/k \rceil$ 턴 루프에서:
  * 단순 raw 출력은 누적 방출 토큰이 $\Theta(bN^2/k)$, 누적 어텐션 입력 토큰이 $\Theta(bN^3/k^2)$로 폭발합니다.
  * 기존 **무상태(stateless) CLI 압축기**는 상수배 $\alpha$만 줄일 뿐 동일한 이차/삼차 점근 스케일링을 벗어나지 못합니다.
* **정리 2 (Forward Semantic Delta 선형화):** 각 트레이스백을 최초 발생(또는 내용 변경) 시 단 1회만 방출하고 미변경 항목을 1줄 핸들로 접으면 지배항이 $O(bN^2/k) \to O(bN)$으로 **점근적으로 선형화**됩니다.
* **정리 3 (Two-Tier KV-Cache Prefix-Stability Dominance):** 상용 프롬프트 캐싱 가격 모델(Anthropic $1.25\times$ write / $0.10\times$ read, OpenAI $0.50\times$ read, Gemini $0.25\times$ read)에서 과거 대화 히스토리를 수정/잘라내는 프록시(`HistoryTrim`)는 잔여 히스토리 비율이 $H_t / L_{t-1} > r_c / w_c$ (Anthropic 기준 **단 8% 초과**)일 때 **오히려 압축을 안 한 Raw보다 API 비용이 더 비싸지는 역설(Negative ROI)**이 발생함을 증명했습니다.
* **정리 4 (Flake-Aware Cycle Soundness — `v0.4.0` 신규):** 워크스페이스 해시가 실제로 변경되었고 반복 진단 집합 전체가 환경성/일시적 장애($D_t \subseteq \mathcal{T}_{\mathrm{trans}}$, 예: `TimeoutError`, 네트워크 리셋)인 경우, 하드 진동 경고를 비차단 권고(`FLAKE_SUSPECT`)로 강등함으로써 **결정론적 로직 진동에 대한 100% 재현율을 유지하면서 Flaky 테스트 오탐을 0%로 차단**함을 증명했습니다.

### 2. 시스템 아키텍처 (Section 3)
* 외부 의존성 0개 Go 정적 바이너리 (3.2–3.5 MB), 핵심 델타 연산 **30.3 µs/op**
* 휘발성 토큰 제거 정규화 + 6종 시맨틱 파서(멀티라인 에러 블록 `[xN]` 중복제거 포함) + 충돌 없는 세션 전역 무손실 드릴다운 스토어(`r<seq>-e<i>`)
* Git/파일시스템 지문 기반 **Flake-Aware 안티-스래싱 회로 차단기** (`NO-OP`, 주기-$p$ 상태 진동 `A→B→A`, `FLAKE_SUSPECT`, 리아푸노프 정체, 수정 파일 인과 매핑 `[CAUSAL: edited]`)
* 델타 파일 리더(미변경 1줄 증명, 줄번호 LCS diff, Go AST/멀티언어 아웃라인), 락파일·생성코드 접기 `noecho diff`, 오프라인 세션 감사기 `noecho audit`, 6-도구 MCP 서버

### 3. 5개 재현 실험 결과 (Section 4)
* **Study 1 (점근 스케일링 & 3사 KV-Cache 비용):** $N=64, b=50$에서 방출 토큰 **-98.4%**, 누적 어텐션 **-97.7%**, Anthropic 캐시 비용 **43.1배 절감** (\$13.61 → \$0.32, 캐시 히트율 95.5%). `HistoryTrim`은 $N=16$에서 캐시 히트율이 82.1%→26.2%로 붕괴하며 Raw 대비 **+33.5% 비용 증가**를 실증.
* **Study 2 (실제 `pytest`/`go test` 라이브 실행 + 6단계 컴포넌트 절제 실험):** 6개 생태계 평균 방출 토큰 **-69.9%** (95% CI: `[59.4%, 80.5%]`), Anthropic 캐시 비용 **-45.6%**. 절제 실험에서 단순 ANSI 정리만으로는 0.9% 절감에 그치며, 시맨틱 델타(+29.5%p)와 상태 기반 `git diff`(+35.3%p)가 핵심 동력임을 입증.
* **Study 3 (안티-스래싱 탐지 정확도 + Flaky 테스트 스트레스 테스트):** 결정론적 60개 궤적에서 **Precision 100.0%, Recall 100.0%, F1 100.0%, FPR 0.0%**. 정리 4 적용 후 적대적 Flaky 테스트 10개 궤적에서 오탐 하드 진동 **5/10 → 0/10**, 오탐 정체 **5/10 → 0/10**, 비차단 `FLAKE_SUSPECT` **5/10** 정확 분류.
* **Study 4 (자기 피드백 3대 버그 발견·해결 및 무손실 검증):** 자체 평가 하네스로 발견한 3건의 구조적 약점을 모두 해결 — 다중 명령 드릴 ID 충돌(**82.2% → 100.0%**), 범용 파서 멀티라인 블록 중복(**80.0% → 100.0% F1**, 6개 파서 전원 100.0% F1), Flaky 스트레스 특이도(**50.0% → 100.0%**).
* **Study 5 (폐루프 정책 시뮬레이션 30태스크 + ±15% 토크나이저 민감도 — `v0.4.0` 신규):** 시드 `20261226` 30개 태스크에서 평균 턴 **14.90 → 10.73 (-28.0%)**, 평균 방출 토큰 **35,626 → 4,279 (-88.0%)**, 평균 Anthropic 비용 **\$0.3016 → \$0.0626 (-79.2%, 4.8배 절감)**, 낭비된 스래싱 턴 **261 → 83 (-68.2%)**, 60k 컨텍스트 예산 내 완료율 **76.7% → 100.0% (+23.3%p)**. ±15% 토크나이저 스케일 변화에도 Anthropic 비용 절감률은 **90.34%–91.43%**로 안정 유지.

---

## arXiv / 학회 게재 절차 (바로 제출 가능)

### Step 1. 저자 정보 입력
[`paper/main.tex`](main.tex) 상단의 `\author{...}` 블록에 본인 영문 이름, 소속(또는 Independent Researcher), 이메일을 입력합니다.

```bash
# 수정 후 5개 실험 + 벡터 그래프 + PDF + arXiv 번들 원커맨드 재빌드
make paper
```

### Step 2. arXiv 업로드 (`cs.SE` 주 카테고리 + `cs.AI` 교차 등록 추천)
1. [https://arxiv.org/submit](https://arxiv.org/submit) 로그인 → **Start New Submission**
2. 카테고리 선택: **Primary: `cs.SE` (Software Engineering)**, **Cross-list: `cs.AI` (Artificial Intelligence)** (또는 `cs.CL`)
3. 파일 업로드: `paper/arxiv_bundle.tar.gz` 업로드 (번들 안에 `main.tex`, `main.bbl`, `references.bib`, `figures/*.pdf`가 모두 포함되어 arXiv TeX 컴파일러에서 바로 빌드됩니다)
4. 라이선스 선택: **CC BY 4.0** 또는 **arXiv non-exclusive license**
5. 프리뷰 PDF 확인 후 제출 완료!

---

## AI 에이전트 자기 개선 연구 시리즈 (Self-Feedback ACI Lab)
1. **Paper #1 — [`NoEcho`](https://github.com/toddsky04-alt/noecho) (완료, `v0.4.0`):** 관찰 채널(Observation Channel)의 이차 에코 증폭 & 루프 스래싱 제거
2. **Paper #2 — [`AtomPatch`](https://github.com/toddsky04-alt/atompatch) (진행/배포):** 변경 채널(Mutation Channel)의 패치 실패·부분 커밋 오염·크로스파일 심볼 단절을 사전 AST/의존성 트랜잭션으로 차단
