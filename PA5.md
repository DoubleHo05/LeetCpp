# PA #5 — Final build and operations

Submission deadline is 23 December 2026 at 22:00 ICT. Keep the public deployment on the commit tagged `pa5` throughout marking, from 24 December through 30 December 2026 at 22:00 ICT.

## Public deployment

| Item | Submission detail |
| --- | --- |
| Public HTTPS URL | Pending — deployment owner |
| Version endpoint and deployed commit hash | `GET /version` is implemented in the API. Set `DEPLOY_COMMIT_SHA` on the host or build from a Git checkout that embeds `vcs.revision`; the endpoint reports `unknown` if neither is available. Deployment owner must record the public endpoint URL and verify its hash against tag `pa5`. |
| Deploy steps and environment configuration locations | Pending — deployment owner. Record the actual steps for the frontend, API, worker and database. Record configuration locations without secret values. |
| Rollback to the previous release | Pending — deployment owner. Record the previous release identifier, exact steps and how to verify the restored version. |
| Marking access | Package `ACCESS.md` in the zip with dedicated marking accounts for each role, two student accounts and read-only observability access. Add it to `.gitignore` before creating it. |

The [PA03 hosting record](https://github.com/DoubleHo05/LeetCpp/blob/e29e264/PA3.md#hosting) names the earlier Vercel frontend `https://leetcpp-fe.vercel.app/` and Render API `https://leetcpp-backend.onrender.com/`. These are **historical PA03 URLs**, not verified PA05 endpoints. The PA05 deployment details above remain pending.

### Deployment runbook to complete on the existing hosts

1. Run `make check` on the final commit, push the PA05 branch, then have an authorized team member tag that exact commit `pa5` and push the tag. Record the full tag SHA and previous working release SHA here. Verify the remote branch SHA before deployment; no `pa5` tag or public deployment is evidenced here yet.
2. In the Render API service, deploy the commit tagged `pa5` using the [PA03 Go build, migration, start and health configuration](https://github.com/DoubleHo05/LeetCpp/blob/e29e264/PA3.md#hosting). Keep `DATABASE_URL` in Render's service environment, set `DEPLOY_COMMIT_SHA` to the full tag SHA, and provide the 80 load student tokens in `LOAD_STUDENT_TOKENS` throughout the marking window so the graders can rerun the load test. The startup migration applies the additive `005_appeals.sql` schema before the API serves requests. Confirm the worker can still connect and run its Docker sandbox.
3. The project owner confirms that the existing Vercel project is connected to this checkout's `origin` (`DoubleHo05/LeetCpp`). The production branch and latest deployed commit are not yet verified. Check Project Settings → Environments → Production → Branch Tracking and the latest production deployment's source branch and SHA. A push to `feat/pa5-handover` may create only a preview deployment if another branch is configured for production. Deploy the exact commit tagged `pa5` through the production branch or a verified production deployment, and require its SHA to match the tag. Keep root directory `frontend` and `API_BASE_URL` pointing to the public HTTPS API origin in the Vercel project settings. Keep the model key and database URL in the trusted worker's secret environment, outside the frontend and submission sandbox.
4. Record the public frontend URL, API URL, `GET /healthz` result and `GET /version` JSON. Require the version response's `commit` to equal the full `pa5` SHA. Complete a real TA/student walkthrough and record a trace, dashboard and alert evidence before claiming the deployment is ready for marking.
5. For rollback, select the recorded previous successful release in both Render and Vercel and restart the worker at that release. Confirm `/healthz`, `/version` and one TA/student read path afterward. The appeals migration is additive; do not delete appeal data as part of a release rollback. Record the exact release IDs and restore steps after performing a rehearsal.

The Vercel production branch, Render connected repository, deployed revision, prior release ID and rollback rehearsal are not yet verified. The deployment owner must replace the pending cells above with the actual values and evidence.

## Product-owner FAQ

| Decision for PA05 | Source |
| --- | --- |
| Students receive judge results for their submissions. The latest submission before the deadline is the one counted, and only the counted submission belongs in the review queue. | [FAQ-02](https://github.com/tkob-team/LeeTKOB-FAQ/blob/main/FAQ.md#faq-02) |
| Before Publish, students see judge results and constraint reviews remain private. After Publish, students see their own deductions with the constraint, amount, evidence and reason. | [FAQ-08](https://github.com/tkob-team/LeeTKOB-FAQ/blob/main/FAQ.md#faq-08) |
| Each constraint is deducted at most once for a submission, even with multiple evidence lines. The deduction amount comes from the constraint; a different per-submission mark requires a reasoned TA correction. | [FAQ-11](https://github.com/tkob-team/LeeTKOB-FAQ/blob/main/FAQ.md#faq-11) |
| Publish the whole lab once the deadline has passed and the review queue is clear. Later changes to individual marks require a reason and preserve the prior mark in the audit history. | [FAQ-12](https://github.com/tkob-team/LeeTKOB-FAQ/blob/main/FAQ.md#faq-12) |
| A student may appeal an individual deduction on their own submission within seven days after publication. The TA records a reason for either outcome. Acceptance removes the deduction and updates the mark. | [FAQ-13](https://github.com/tkob-team/LeeTKOB-FAQ/blob/main/FAQ.md#faq-13) |
| A rejected appeal stays closed. A TA can correct the mark separately with a recorded reason. Verify rejection in the walkthrough. Use a separate deduction or lab to demonstrate acceptance. | [FAQ-14](https://github.com/tkob-team/LeeTKOB-FAQ/blob/main/FAQ.md#faq-14) |

The existing [PA04 local verification](PA4.md#local-verification) and [Publish gate tests](backend/internal/api/postgres_human_gate_test.go) cover review and visibility of the **total** deduction. This branch adds itemized deductions, client polling and appeal code. Publish now refuses an open lab with `submission-window-open`. The expanded PostgreSQL integration test and `make check` passed against local PostgreSQL after the deadline and review changes; see the [local check record](docs/evidence/pa5-local-checks.md). The public PA05 walkthrough remains pending.

### Published deduction detail: current state and handoff

The PA04 student page showed only `Published deduction: X points` after **Refresh submission**. This branch extends `GET /submissions/{submissionId}` with `deductions`, `score` and `appeals` after Publish. Each deduction includes the verdict ID, constraint ID and text, amount, evidence lines and reason. The student page renders these details and polls the submission endpoint every two seconds while it is open. The TA review queue remains TA-only and sampled. The counted submission is now the latest one received by the lab deadline; older and late submissions cannot block Publish, receive a published mark or be appealed. The in-memory and PostgreSQL checks pass locally.

The API includes confirmed, TA-reviewed violations with nonzero deductions and omits proposals, `unsure` verdicts and zero deductions. Before Publish it omits both totals and details; another student still receives 404. A TA may enter a student-facing review reason; if omitted, the API stores a generic explanation. Review now requires a `pass` or `violation` decision and derives the deduction from the constraint; an `unsure` changed to `violation` requires a matching code line as evidence. This behavior still needs the PostgreSQL and frontend checks below.

The appeal API accepts one explained appeal per published deduction within seven days, and lets the owning class's TA accept or reject it with a reason. Acceptance removes that deduction and changes the displayed mark; a rejected appeal stays closed. PostgreSQL stores the decision and an audit row. The [API contract](docs/contract/pa5-appeals.md) records the endpoints, response fields and refused-request errors. The [in-memory API checks](backend/internal/api/appeals_test.go), [PostgreSQL check](backend/internal/api/postgres_human_gate_test.go) and [frontend behavior tests](frontend/app/page.pa5.test.tsx) passed locally with `PA4_TEST_DATABASE_URL` against a disposable schema. Exercise the six rubric steps on the tagged public URL next. Verify that a pre-Publish appeal is refused, another student's appeal gets 404, the owner sees each published detail, the TA's rejection reason appears to the student, and a separate accepted appeal changes the mark. [FAQ-13](https://github.com/tkob-team/LeeTKOB-FAQ/blob/main/FAQ.md#faq-13) · [FAQ-14](https://github.com/tkob-team/LeeTKOB-FAQ/blob/main/FAQ.md#faq-14)

For the local PostgreSQL check, start the configured service with `docker compose up -d --wait postgres` from the repository root. Then run `PA4_TEST_DATABASE_URL='postgres://leetkob:leetkob-local@127.0.0.1:54329/leetkob?sslmode=disable' go test ./internal/api -run TestPostgresHumanGate -v` from `backend/`. The test uses and drops a separate schema. This is a local check, not evidence of the public deployment.

## Observability, SLO and alert

| Item | Submission detail |
| --- | --- |
| Searchable logs, trace viewer and dashboard | Pending — deployment owner. Add read-only links and one walkthrough submission ID with the corresponding time. The trace needs to cover API, queue, worker, sandbox judge, hard rules, model calls and stored verdict. |
| SLO | Pending — deployment owner. Specify the measured submission-to-result indicator, target and measurement window. |
| Alert and firing evidence | Pending — deployment owner. Link the configured rule, the firing timestamp and the matching logs or notification. |
| Model spend | Pending — deployment owner. Link the dashboard view that shows the deployed model, one lab's measured spend and its cap. |

Local code now emits searchable `submission_id=... stage=...` entries when the API accepts a submission, the worker dequeues and tests it, hard rules or the model decide constraints, and verdicts are persisted. The [observability runbook](docs/observability/pa5-runbook.md) defines panel queries, a proposed 99% within 15 minutes SLO over 24 hours, alert conditions and the evidence to capture. The [local check record](docs/evidence/pa5-local-checks.md) includes the passing gate after these log changes. A deployed log search, dashboard, firing alert and actual trace viewer remain pending; these log entries alone are not end-to-end trace evidence.

## Load test

Prepare an open load-test lab with synthetic data and 80 distinct student accounts enrolled in the same class. The bundled [submission](load/submission.cpp) reads two integers and prints their sum. Give the lab matching tests and at least one semantic constraint so a test-passing submission reaches the model. Keep the judge sandbox and model spending cap enabled.

The deployment owner creates `.env.pa5-load` locally. This filename is covered by the existing `.gitignore` rule. Supply the API base URL and lab UUID, and replace the sample token list with all 80 distinct student bearer tokens on one line. Set the same `LOAD_STUDENT_TOKENS` JSON array as a secret environment variable on the trusted API process, which registers 80 separate `class-a` student identities; the load lab must belong to `class-a`. The API rejects an array that is not exactly 80 distinct nonempty tokens. The supplied local `env.pa5-load` is currently an empty template, so it is not a runnable load configuration or evidence of a load run. Keep the filled file out of the submission zip and give graders dedicated credentials through `ACCESS.md`.

```dotenv
BASE_URL=https://<api-host>
LOAD_LAB_ID=<open-test-lab-uuid>
LOAD_STUDENT_TOKENS=["<student-01-token>","<student-02-token>","<student-80-token>"]
```

From the repository root, build once and then run the container without mounts.

```sh
docker build -t leetkob-pa5-load ./load
docker run --rm --env-file .env.pa5-load leetkob-pa5-load
```

The runner releases all 80 first attempts together and reuses each account's idempotency key on a retry. Its JSON reports the client-side send window, accepted and final counts, failures by status, observed duplicate IDs or student identities, p50/p95 time to the first poll that sees the result, and observed drain time for the run's submissions. A 429 handled by a retry stays visible in the HTTP counters. The runner exits nonzero if it misses the client-side target or sees 5xx responses.

**Run report:** [load/RESULT.md](load/RESULT.md) is ready for the deployment owner to fill after the public run. The Docker image build passed locally; no public load run has been performed. Record the actual deployed commit and copy the JSON output. Confirm arrival timing, queue drain and the number of stored submissions using dashboard or server-side evidence. The public submission API does not expose model telemetry, so the runner emits null for model counts and cost. Use the reported submission IDs to record the distinct submissions that reached the model, call count and USD cost from read-only telemetry. Include a dashboard screenshot during the run, the first bottleneck and the linked tuning commit. Note any spending-cap fallback to `unsure`.

## Incident post-mortem

[Fresh-checkout CI failed to resolve `LayoutProps`](docs/postmortem/2026-11-01-layoutprops-ci.md)

## Walkthrough recording

**Link pending.** Record one continuous screen capture of at most 10 minutes on the public URL after tagging `pa5`. Follow the rubric's six steps, including both refused appeal attempts, the published deduction and the TA's rejection reason. The FAQ allows a separate mark correction and keeps the rejected appeal closed.

## Submission evidence

See [self-assessment](SELF_ASSESSMENT_REPORT.md) and [AI log](AI-LOG.md). Update the claimed total from final evidence before naming the zip.
