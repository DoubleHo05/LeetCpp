# PA #5 — Final build and operations

Submission deadline is 23 December 2026 at 22:00 ICT. Keep the public deployment on the commit tagged `pa5` throughout marking, from 24 December through 30 December 2026 at 22:00 ICT.

## Public deployment

| Item | Submission detail |
| --- | --- |
| Public HTTPS URL | Pending — deployment owner |
| Version endpoint and deployed commit hash | Pending — deployment owner. Verify the reported hash against `pa5`. |
| Deploy steps and environment configuration locations | Pending — deployment owner. Record the actual steps for the frontend, API, worker and database. Record configuration locations without secret values. |
| Rollback to the previous release | Pending — deployment owner. Record the previous release identifier, exact steps and how to verify the restored version. |
| Marking access | Package `ACCESS.md` in the zip with dedicated marking accounts for each role, two student accounts and read-only observability access. Add it to `.gitignore` before creating it. |

The prior [PA03 hosting notes](https://github.com/DoubleHo05/LeetCpp/blob/e29e264/PA3.md#hosting) are available for the handoff. The PA05 deployment details above are pending.

## Product-owner FAQ

| Decision for PA05 | Source |
| --- | --- |
| Students receive judge results for their submissions. The latest submission before the deadline is the one counted, and only the counted submission belongs in the review queue. | [FAQ-02](https://github.com/tkob-team/LeeTKOB-FAQ/blob/main/FAQ.md#faq-02) |
| Before Publish, students see judge results and constraint reviews remain private. After Publish, students see their own deductions with the constraint, amount, evidence and reason. | [FAQ-08](https://github.com/tkob-team/LeeTKOB-FAQ/blob/main/FAQ.md#faq-08) |
| Publish the whole lab once the deadline has passed and the review queue is clear. Later changes to individual marks require a reason and preserve the prior mark in the audit history. | [FAQ-12](https://github.com/tkob-team/LeeTKOB-FAQ/blob/main/FAQ.md#faq-12) |
| A student may appeal an individual deduction on their own submission within seven days after publication. The TA records a reason for either outcome. Acceptance removes the deduction and updates the mark. | [FAQ-13](https://github.com/tkob-team/LeeTKOB-FAQ/blob/main/FAQ.md#faq-13) |
| A rejected appeal stays closed. A TA can correct the mark separately with a recorded reason. Verify rejection in the walkthrough. Use a separate deduction or lab to demonstrate acceptance. | [FAQ-14](https://github.com/tkob-team/LeeTKOB-FAQ/blob/main/FAQ.md#faq-14) |

The existing [PA04 local verification](PA4.md#local-verification) and [Publish gate tests](backend/internal/api/postgres_human_gate_test.go) cover review and deduction visibility. The public PA05 walkthrough, automatic judge-status updates and appeal scenarios still need verification.

## Observability, SLO and alert

| Item | Submission detail |
| --- | --- |
| Searchable logs, trace viewer and dashboard | Pending — deployment owner. Add read-only links and one walkthrough submission ID with the corresponding time. The trace needs to cover API, queue, worker, sandbox judge, hard rules, model calls and stored verdict. |
| SLO | Pending — deployment owner. Specify the measured submission-to-result indicator, target and measurement window. |
| Alert and firing evidence | Pending — deployment owner. Link the configured rule, the firing timestamp and the matching logs or notification. |
| Model spend | Pending — deployment owner. Link the dashboard view that shows the deployed model, one lab's measured spend and its cap. |

## Load test

Prepare an open load-test lab with synthetic data and 80 distinct student accounts enrolled in the same class. The bundled [submission](load/submission.cpp) reads two integers and prints their sum. Give the lab matching tests and at least one semantic constraint so a test-passing submission reaches the model. Keep the judge sandbox and model spending cap enabled.

The deployment owner creates `.env.pa5-load` locally. This filename is covered by the existing `.gitignore` rule. Supply the API base URL and lab UUID, and replace the sample token list with all 80 distinct student bearer tokens on one line. Keep the file out of the submission zip and give graders dedicated credentials through `ACCESS.md`.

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

**Run report:** [load/RESULT.md](load/RESULT.md) is ready for the deployment owner to fill after the public run. Record the actual deployed commit and copy the JSON output. Confirm arrival timing, queue drain and the number of stored submissions using dashboard or server-side evidence. The public submission API does not expose model telemetry, so the runner emits null for model counts and cost. Use the reported submission IDs to record the distinct submissions that reached the model, call count and USD cost from read-only telemetry. Include a dashboard screenshot during the run, the first bottleneck and the linked tuning commit. Note any spending-cap fallback to `unsure`.

## Incident post-mortem

[Fresh-checkout CI failed to resolve `LayoutProps`](docs/postmortem/2026-11-01-layoutprops-ci.md)

## Walkthrough recording

**Link pending.** Record one continuous screen capture of at most 10 minutes on the public URL after tagging `pa5`. Follow the rubric's six steps, including both refused appeal attempts, the published deduction and the TA's rejection reason. The FAQ allows a separate mark correction and keeps the rejected appeal closed.

## Submission evidence

See [self-assessment](SELF_ASSESSMENT_REPORT.md) and [AI log](AI-LOG.md). Update the claimed total from final evidence before naming the zip.
