# AI-LOG.md

Chronological, dated log of AI-assisted work on this repository (LeeTKOB /
LeetCpp). Entries record what was decided, what actually went wrong, and how
it was fixed. Rules in `AGENTS.md` that grew out of an entry cite the entry
number so the rule can be traced back to the incident.

## Tools used, and for what

| Tool | Part of the work |
|---|---|
| **MiMoCode** (CLI coding assistant) | All PA#2 work: the contract draft, the Go handler and contract tests, `ci.yml`, `AGENTS.md`, the PA#2 evidence audit, the deliberate contract break, the branch-protection fix, `PA2.md`, `SELF_ASSESSMENT_REPORT.md` |
| Go toolchain (`go test`, `go vet`, `gofmt`) | Backend checks and the contract suite |
| pnpm + eslint + prettier + tsc + vitest | Frontend checks |
| GitHub Actions, `checks` job | Runs `make check` on every PR and on the `pa2` tag |
| GitHub REST API | Reading and correcting the `main` branch-protection rule |

Entries #1–#9 come from the initial PA#2 harness build; entries #10 onward
also record the tool where it matters to the incident.

## Changed / Rejected

| | Entry | What |
|---|---|---|
| **Changed** | #11 | The CI workflow the assistant wrote could never run for the `pa2` tag the rubric asks for — found while filling in `PA2.md` links. |
| **Changed** | #12 | The branch-protection rule required *no* status check, so a red PR was still mergeable — found by reading the rule over the API instead of trusting the README. |
| **Changed** | #2, #9 | Test helpers that hard-coded expectations; a `typecheck` script that depended on a local `.next/` cache. |
| **Rejected** | #13 | Force-moving the `pa2` tag so the tag's own CI-run link would land inside the tagged tree. |

---

## 2026-10-31 #1 — PA#2 harness: contract first, then code

**What:** Started the PA#2 harness/quality-gate milestone. Chose
`POST /labs/{labId}/submissions` as the endpoint to contract, per the brief's
guidance ("the endpoint whose errors you would least like a stranger to see").
A retried upload silently creating a second submission is exactly that kind of
error.

**Decision:** Wrote `docs/contract/post-labs-labid-submissions.md` before any
handler code. The contract is the specification; the implementation in
`backend/internal/api/submit.go` and the tests in `submit_test.go` serve it.
When code and document disagree, the document wins.

## 2026-10-31 #2 — Incident: test harness hard-coded expectations

**What went wrong:** The first `go test` run of the contract suite failed 2
tests. Both failures were bugs in the **test helpers**, not in the handler:

1. `wantCreated` hard-coded `studentId == "u-alice"`, which is wrong for the
   test that proves idempotency keys are scoped per student (`u-sam` submits
   too).
2. The request helper auto-filled `Idempotency-Key`, so the "empty key"
   request silently became a valid 201 instead of exercising the
   `400 invalid-idempotency-key` rule.

**Fix:** Corrected the helpers so they express the contract (expected student
id is now a parameter; the empty-key case builds its own request). No
assertion was relaxed; the handler was not touched.

**Rule that grew from it:** `AGENTS.md` → Never → "Never modify tests just to
make implementation pass." The distinction: a broken *harness* may be fixed to
match the contract; a failing *assertion* means the code (or, after a contract
change, the contract first) is what gets fixed.

## 2026-10-31 #3 — Incident: the format check caught a new file

**What went wrong:** The first run of the quality gate reported
`backend/internal/api/submit_test.go` from `gofmt -l` — a newly written file
was not formatted.

**Fix:** `gofmt -w backend`. The gate is green again.

**Rule that grew from it:** `AGENTS.md` → Never/conventions → run `make check`
before every push; never merge on a red `make format-check`.

## 2026-10-31 #4 — Deliberate contract break (evidence that the tests bite)

**What:** To demonstrate that the contract tests actually catch violations,
the handler was broken on purpose: `idempotency-key-reused` returned `400`
instead of the contracted `409`.

**Result:** `go test` went red:

```
submit_test.go:274: status = 400, want 409
--- FAIL: TestIdempotencyKeyReused409
```

**Fix:** Restored `http.StatusConflict` in `submit.go`. The test file was not
edited in the fix — the code violated the contract, the test was right.

**Evidence plan:** once the team authorizes commits/push, this becomes a
break-commit with CI red, then a fix-commit with CI green, and the links go
into `README.md` §8 as the "gate bites" evidence required by the rubric.

## 2026-10-31 #5 — Decision: idempotent replay resolves before business rules

**What:** Error-precedence design question: a retry of an already-accepted
upload arrives after the submission window has closed. Return the original
result, or reject with `submission-window-closed`?

**Decision:** The contract's precedence list (§5) resolves the idempotent
replay *before* lab/role/window rules. A retry never creates, and "safe to
retry" must hold at exactly the wrong moment too. Covered by
`TestReplayWinsOverClosedWindow`.

**Rule that grew from it:** `AGENTS.md` → Never → never reorder the
error-precedence list in code alone; contract, implementation, and tests
change together.

## 2026-10-31 #6 — Decision: spending cap before any model key exists

**Decision:** README §7 now states the model key carries a hard cap of
**USD 15 per calendar month**, set in the provider's billing console before
the key is issued. No provider is enabled yet, so no key exists yet — the cap
rule is in place first. Unit tests must never call the real model
(`AGENTS.md` → Never).

## 2026-10-31 #7 — Decision: CI runs `make check` verbatim

**Decision:** `.github/workflows/ci.yml` runs exactly `make check` — the same
command the README documents. No CI-only scripts, so "works on my machine"
and CI cannot diverge. Branch protection on `main` must require the `checks`
status (README §8) so a red check blocks the merge instead of merely
complaining.

## 2026-10-31 #8 — Secrets and history audit

**Checked:** `git log` contains a single commit (`267b579 Initial commit`,
README only) — no secret has ever been committed. `.gitignore` covers
`.env`/`.env.*` with an exception for `.env.example`, which lists variable
names without values. The submission sandbox must never receive the model key
or any application secret (`AGENTS.md` → Never).

## 2026-11-01 #9 — Incident: CI caught a "works on my machine" typecheck

**What went wrong:** The first real CI run of `make check` went **red**:
`app/layout.tsx(20,50): error TS2304: Cannot find name 'LayoutProps'` — while
`pnpm typecheck` had been green locally the whole time.

**Root cause:** `LayoutProps` is a *generated* global type (Next 16 writes it
into `.next/types/routes.d.ts` during `next dev` / `next build` /
`next typegen`). A local `.next/` cache from earlier runs made `tsc` pass; CI
starts from a fresh checkout with no `.next/`, so the type did not exist. Same
command, different machine state — exactly the failure the "same commands
locally and in CI" rule exists to expose.

**Fix:** the frontend `typecheck` script is now `next typegen && tsc --noEmit`
(per Next 16's docs: these helpers are "generated when running either
`next dev`, `next build` or `next typegen`"). Verified by deleting `.next/`
and running the check clean — green. `make check` green end to end.

**Rule reinforced:** a local green that depends on build artifacts is not
evidence; only a fresh-clone run is. The red CI run on the PA#2 PR was the
gate doing exactly its job.

## 2026-11-11 #10 — The deliberate contract break, executed for real

**What:** Entry #4 above rehearsed the contract break locally and left an
"evidence plan" for later. That plan is now done. Tool: MiMoCode.

**What happened, in order:**

1. `backend/internal/api/submit.go` was changed so `idempotency-key-reused`
   returned `400` where
   [`docs/contract/post-labs-labid-submissions.md`](docs/contract/post-labs-labid-submissions.md)
   §5 contracts `409`. `submit_test.go` was not opened or edited.
2. Commit `6805acb` pushed to `pa2/contract-break`, PR #2 opened. `checks`
   went **red** — run
   [`42879941393`](https://github.com/DoubleHo05/LeetCpp/actions/runs/42879941393):
   `submit_test.go:274: status = 400, want 409`.
3. Merging was attempted while red and GitHub refused it outright:
   `Required status check "checks" is failing.` The PR reported
   `mergeable_state: blocked`.
4. Commit `9047e6e` restored `http.StatusConflict`. `checks` went **green** —
   run [`42880430692`](https://github.com/DoubleHo05/LeetCpp/actions/runs/42880430692).
5. PR #2 merged with a merge commit, so both commits stay in `main`'s history
   as the evidence.

**Changed:** nothing in the test suite. The only file touched in either commit
is `submit.go`. That is the point of the exercise: the code violated the
contract, the assertion was right.

## 2026-11-11 #11 — Changed: the CI workflow could never run for the tag

**What went wrong:** The assistant wrote `.github/workflows/ci.yml` (entry #7)
triggering on `pull_request` and on `push` to `main` only. PA#2 asks for "the
CI run for the tag", and pushing the `pa2` tag starts **no** workflow. The
evidence link in `PA2.md` could never be filled in — a check that cannot run
is the same defect as a check that cannot fail.

**How it was found:** not by reading the workflow, but by trying to fill in
`PA2.md` and realising the slot had no possible value. Writing the evidence
first exposes the gaps that reading the code does not.

**Fix:** `on: push: tags: [pa2]` added to the same workflow. Same job, same
command, still `make check`.

**Rule reinforced:** every artifact the rubric asks for must have a real way
to come into existence. If it cannot, the harness is wrong.

## 2026-11-11 #12 — Changed: branch protection required no status check

**What went wrong:** `main` *had* a protection rule (PR required, admins
enforced, force pushes off), and `README.md` §8 said the `checks` status must
be required. The rule's `required_status_checks` was in fact **empty**. A red
PR could have been merged. The documentation and the setting disagreed.

**How it was found:** the assistant read the rule over the GitHub API rather
than trusting the README's description of it — `GET /branches/main/protection`
returned `contexts: []`. Documentation of a safety setting is not evidence
that the setting exists.

**Fix:** `checks` is now a required status on `main`, with `strict: true`
(the branch must be up to date and the check green before merging). The API
response after the change is kept as
[`docs/evidence/branch-protection.json`](docs/evidence/branch-protection.json).
The refusal quoted in entry #10 step 3 is the same setting biting.

**Rule reinforced:** never document a safety control without reading the
control back. `AGENTS.md` → Never → "never weaken sandbox restrictions or CI
checks" covers the failure mode; this entry is the read-back habit that
catches the silent version of it.

## 2026-11-11 #13 — Rejected: force-moving the `pa2` tag

**What was proposed:** PA#2 wants "the CI run for the tag" linked from
`PA2.md`, but the run URL only exists after the tag is pushed — so the tagged
tree cannot contain the link to its own run. The assistant considered
finishing `PA2.md`, tagging, then `git tag -f pa2` to re-point the tag at a
follow-up commit that records the URL.

**Rejected.** Force-moving a published tag is exactly the kind of destructive,
hard-to-reverse git action `AGENTS.md` forbids, and it would make the tag's
tree lie about its own history. Instead: the tag points at the deliverables
commit, `PA2.md` links the `checks` run of that exact commit (the run every
reviewer sees next to it), and the tag's own run URL is recorded in the
submission zip, which is taken from `main` after that commit. The evidence is
complete without rewriting anything.

## 2026-11-24 #14 — PA#3 baseline audit and branch setup

**Tool:** Antigravity Agent, git.
**What:** Audited PA#2 artifacts, stack conventions (`AGENTS.md`), and contract rules (`docs/contract/post-labs-labid-submissions.md`). Summarized baseline in `docs/pa3-baseline.md`. Confirmed role isolation: student submit returns initial status "queued", TAs of other classes receive 404/403.

## 2026-11-24 #15 — Changed: Go toolchain version in go.mod

**Tool:** Go toolchain (`go version go1.27.0 windows/amd64`).
**What went wrong:** `backend/go.mod` declared `go 1.27.3`. When running tests locally, Go toolchain management attempted to download `go1.27.3` over network, which caused test execution to hang.
**Fix:** Changed `go 1.27.3` to `go 1.27.0` in `backend/go.mod` to match the installed compiler. Local tests execute immediately without network dependency.

## 2026-11-24 #16 — Rejected: Direct model invocation from request handler

**Tool:** Architecture design, Go.
**What was proposed:** An early shortcut to directly call the LLM during `POST /labs/{labId}/submissions` and return the verdict to the user.
**Rejected:** Violated the Syllabus Rule and Rubric Criterion 2. Submissions must be enqueued onto a `jobs` table with `FOR UPDATE SKIP LOCKED`, and judged by an isolated worker process. Verdicts land exclusively in the TA's review queue.

## 2026-11-24 #17 — Rejected: Raw regex matching for hard rules

**Tool:** AST Engine design, Go.
**What was proposed:** Using regular expressions on the raw source code text to detect calls to banned functions like `std::sort`.
**Rejected:** Fails on compliant trap cases: (1) `namespace MyLib { void sort(...) {} }` calling `MyLib::sort`, (2) banned names mentioned in comments (`// do not use std::sort`), (3) string literals (`"std::sort"`), (4) `#include <algorithm>` used solely for `std::swap`. Built a syntax-aware parser (`backend/internal/hardrules/engine.go`) that strips comments and string literals while preserving line indices.

## 2026-11-24 #18 — Changed: Infinite loop in CleanCodeAndStripComments parser

**Tool:** Go test runner (`go test -v -timeout 3s ./internal/modeljudge`).
**What went wrong:** Unit tests hung on `TestCleanCodeAndStripComments`. Stack trace from `testing.startAlarm` revealed `strings.Builder.WriteRune` inside `CleanCodeAndStripComments` at line 55 was spinning indefinitely. In `inMultiLineComment`, the `else` branch wrote a space rune without advancing `i++`.
**Fix:** Added missing `i++` inside the multi-line comment `else` branch in `backend/internal/modeljudge/validator.go`. Test passed in 0.00s.

## 2026-11-24 #19 — Decision & Changed: Publish refusal enforcement for unreviewed verdicts

**Tool:** API Handler, Go contract test.
**What:** Implemented `POST /labs/{labId}/publish`. If any submission in the lab has unreviewed verdicts (`reviewed_by_ta == false` for `violation` or `unsure`), the endpoint strictly refuses with `409 Conflict` (type: `unreviewed-verdicts-remain`). Marks cannot be published to students without human TA review.

## 2026-11-29 #20 — Changed: queue storage, sandbox verification, and offline evaluation

**Tool:** Codex, Go and Docker test runners, PostgreSQL, and the published Node evaluator.
**Changed:** Replaced separate in-memory stores with the same PostgreSQL queue. The local walkthrough
stopped the worker, submitted three official sort-merge solutions through the API, started the worker,
and checked six durable verdicts after another restart. The Docker isolation checks now compile and
run all nine existing fixtures. Compared the copied course dataset byte for byte and verified both
rubric hash prefixes before scoring. The first model-off run flagged two local functions under a
`using namespace` directive. Added scope-aware declaration handling and verified zero wrongful
deductions without changing any published files.
**Rejected:** Treating the local run as public-deployment evidence, and filling in provider IDs for
the offline run. The public URLs and real-model report remain pending.

## 2026-11-29 #21 — Changed: provider and pricing

**Tool:** Codex and Google Gemini API documentation.
**Changed:** Replaced the retired Gemini 1.5 Flash configuration with Gemini 3.5 Flash-Lite.
At standard rates, 800 input tokens at $0.30 per million and 50 output tokens at $2.50 per
million give `(800 × 0.30 + 50 × 2.50) / 1,000,000 = $0.000365` per call.
For 80 submissions, `80 × $0.000365 = $0.0292` with one semantic constraint or twice that,
`$0.0584`, with two. These estimates use assumed token counts.
[Provider pricing](https://aistudio.google.com/docs/pricing#gemini-3.5-flash-lite)

## 2026-11-29 #22 — Changed: resumed the real-model dev-set run after rate limiting

**Tool:** Codex, Gemini Developer API, and the unchanged course evaluator.
**Changed:** Gemini returned HTTP 429 after 16 successful responses. Added a
checkpoint so the next attempt retained completed predictions and appended the
remaining pairs, and spaced model requests six seconds apart. The final log has
48 successful provider requests for 47 unique semantic pairs, one extra successful
attempt for a pair whose prediction had not yet been written, and one rate-limited
attempt. Estimated token cost for the 48 successful requests was $0.01794 at
standard rates. The report records one wrongful deduction, 67.6% recall, and 12.7%
unsure. Kept the published labels and the original predictions.
**Rejected:** Starting over and discarding the completed predictions or the
rate-limit incident from the audit trail.

## 2026-12-02 #23 — PA #4 publication and evidence audit

**Tools:** Codex, the Go test runner, disposable PostgreSQL, and the published
Node evaluator.

**Changed:** Extended the human-gate test to read the student's own submission
after the TA enters 2.5 points and before Publish, then again after Publish. The
test failed because the student response still omitted the published deduction.
The API now reads the total from TA-reviewed verdicts after the lab is published,
and the student view displays it. The updated PostgreSQL test passed three runs.

**Rejected:** Using the perfect dev score as a measured held-out result or using
the old three-run series as evidence of final-checker stability. Rescoring the
saved predictions confirmed 37 of 37 violations, zero wrongful deductions, and
zero unsure verdicts for one local run. The self-assessment labels the estimate
and identifies the missing GitHub and deployment evidence.

## 2026-12-02 #24 — Verify the handoff and CI evidence

**Tools:** Codex, Git, GitHub Actions status, and `make check`.

**Changed:** Verified lint, formatting, type checks and tests on a clean
checkout of `e00aa94`. Updated the report with both runs of PR #8, including
the earlier passing team-case job and the failed dev prediction steps.

**Rejected:** Counting a prediction-generation failure as a PR blocked by
an evaluator score. The GitHub API still reported the PR as mergeable.

The new Gemini run stopped at its first semantic pair after four attempts
with HTTP 503 and timeout errors. Retained the earlier complete runs as
the reported measurements.

## 2026-12-02 #25 — Rehearse the marking credential

**Tools:** Codex, Gemini Developer API, GitHub Actions and the published evaluator.

**Changed:** Resumed the interrupted dev-set run with the submission
credential. Verified 47 provider responses and 102 predictions. The evaluator
returned 37 of 37 violations caught, zero wrongful deductions and zero
unsure. Spaced CI requests and extended its existing checkpoint retry to
cover rate limits and deadlines.

**Rejected:** Treating the previous failed CI jobs as evidence of a completed
score or treating the dev-set rehearsal as a held-out result.

## 2026-12-22 #26 — PA #5 post-mortem and submission evidence

**Tools:** Codex, Git, and the public GitHub Actions and pull request metadata.

**Changed:** Drafted the seven-section LayoutProps post-mortem using the
original failure note and the recorded CI steps. The failed quality-check
step finished at 20:31:00 ICT, the fix commit `bb94186` was recorded at
20:41:10 ICT, and the next quality-check step passed at 20:42:01 ICT.
Added the incident to the PA05 handoff and used it as the supported claim in
the provisional self-assessment. [Post-mortem](docs/postmortem/2026-11-01-layoutprops-ci.md) ·
[Failed CI job](https://github.com/DoubleHo05/LeetCpp/actions/runs/41311559092/job/124862846351) ·
[Passing CI job](https://github.com/DoubleHo05/LeetCpp/actions/runs/41312466512/job/124865530657) ·
[Self-assessment](SELF_ASSESSMENT_REPORT.md)

**Rejected:** Using the CI failure timestamp as the time a maintainer saw the
failure. The CI metadata shows when the step failed. The post-mortem records
the maintainer acknowledgement time as unknown.

## 2026-12-22 #27 — PA #5 load runner and local mock verification

**Tools:** Codex, Python 3.12, a loopback HTTP mock, and the Docker CLI.

**Changed:** Added a Docker-packaged runner that releases 80 student POSTs
together, reuses the same idempotency key on retry, and polls the submission
endpoint for final results. Documented the container command and prepared a
report template for the real run. [Runner](load/run.py) ·
[Dockerfile](load/Dockerfile) · [Run instructions](PA5.md#load-test) ·
[Run report template](load/RESULT.md)

**Check:** The final local mock run received all 80 first requests in a
0.094-second window and returned final results for all 80 simulated students.
One injected HTTP 429 produced a same-key retry, with 81 total POST attempts.
A separate local check rejected a duplicate-token list before issuing any
HTTP requests. Python compilation passed. The Docker image build could not
connect to the Docker Desktop Linux engine, so the image build is still
unverified.

**Rejected:** Using mock timings, simulated results or an attempted image build
as evidence of public deployment capacity. The student's status response has
no model-usage or cost fields, so the runner emits nulls for those metrics
and reports submission IDs for matching to server telemetry.

### PA05 operational evidence pending

The deployment owner will add dated Changed / Rejected entries after the
public run, with links to the evidence below.

| Item | Evidence to add |
| --- | --- |
| Deployment | Public HTTPS URL, version output matching the tag, and deploy/rollback steps. |
| Dashboard and alert | Read-only dashboard and trace links, configured SLO and alert rule, and a real firing timestamp matched to logs or a notification. |
| Model and spend | Model used on the public deployment, measured spend in USD for one lab, cap and telemetry source. |
| Public load test | Actual run output, dashboard screenshot and bottleneck evidence in [the run report](load/RESULT.md). |

## 2026-12-23 #28 — PA #5 published deduction documentation

**Tools:** Codex, the PA #5 rubric PDF, and read-only inspection of the API, student page and existing tests.

**Changed:** Documented the current post-Publish total (`deductionApplied`) and the missing per-constraint amount, evidence and reason in [PA5.md](PA5.md#published-deduction-detail-current-state-and-handoff). The product-owner FAQ also exposed a mismatch to resolve: the TA review endpoint accepts an arbitrary deduction, while FAQ-11 ties the deduction to the constraint and requires a reasoned correction for an exception. Updated the feature handoff and self-assessment without changing the provisional score. The supplied load environment file contains empty configuration fields, so no public load result was recorded.

**Rejected:** Claiming that the total shown after a manual Refresh satisfies the rubric's published deduction detail or real-time result requirement. No application code or tests were changed or run in this documentation-only pass.

## 2026-12-23 #29 — PA #5 deduction details and appeal implementation

**Tools:** Codex, the PA #5 rubric, the product-owner FAQ and local source inspection.

**Changed:** Added published deduction items and a score to the student's submission response, polling on the student page, a TA-facing reason input, student appeal submission, TA decisions, and a PostgreSQL migration with a decision audit table. Added in-memory and PostgreSQL API regression checks for appeal and publication behavior. The review queue and published mark now select the student's latest submission, per FAQ-02. Added a `GET /version` endpoint for the deployment owner to compare the running commit with `pa5`. The API can register 80 distinct load-test students from an environment-supplied token list, aligned with the load runner's input. Documented a deployment runbook based on the PA03 hosts while marking its URLs as historical; the PA05 public deployment has not happened.

**Check:** `GOCACHE=/tmp/leetcpp-pa5-go-build go build ./...` passed from `backend/`. A frontend `pnpm typecheck` attempt triggered package downloads because its local Next.js and TypeScript binaries were absent; network resolution failed, so the attempt was stopped and its generated `.pnpm-store` removed. The project owner restored dependencies and ran `make check`: backend vet/build/tests and frontend lint/format/typecheck/tests passed. The owner then started the configured PostgreSQL container and ran `TestPostgresHumanGate` with `PA4_TEST_DATABASE_URL`; it passed on a disposable schema. The assistant did not run tests, as requested.

**Rejected:** Treating local green checks as proof that the public deployment satisfies criterion 2. The branch still needs public walkthrough evidence. The review endpoint's freely entered deduction amount still conflicts with FAQ-11 and requires follow-up.
