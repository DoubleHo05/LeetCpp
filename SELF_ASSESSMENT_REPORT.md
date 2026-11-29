# PA#3 self-assessment

This is a provisional assessment of the locally verified evidence. The public
deployment and `pa3` tag are pending. Re-score this table against
the final tagged submission before using the total in the ZIP filename.

| # | Criterion | Max | Provisional claim | Evidence |
|---|---|---:|---:|---|
| 1 | Deployed end-to-end flow | 15 | 9 | [Local walkthrough](tests/pa3_flow.py) creates the official lab through the API and checks all three submissions, six TA verdicts, and class isolation. Public URL and recording remain pending. |
| 2 | Queue and sandbox | 20 | 16 | [PostgreSQL queue](backend/internal/api/postgres.go), [sandbox fixtures](backend/internal/sandbox/runner_test.go), and the [separate-process test](tests/pa3_flow.py) verify local isolation and verdict persistence. The submission tag still needs a CI run. |
| 3 | Hard rules first | 15 | 15 | [Hard-rule tests](backend/internal/hardrules/engine_test.go), [model skip test](backend/internal/modeljudge/judge_test.go), and the [official offline report](eval/runs/model-off/report.txt) show that all 55 hard-rule pairs received decisions with zero wrongful deductions. |
| 4 | Semantic model | 20 | 19 | The [real-model call log](eval/runs/real-model/model-calls.jsonl) includes genuine provider IDs, prompts and telemetry for all 47 semantic pairs. [README](README.md#model-and-estimated-cost) and [AI log](AI-LOG.md) show the 80-submission cost estimate. |
| 5 | First limits and review queue | 10 | 9 | [Model tests](backend/internal/modeljudge/judge_test.go) cover schema rejection and timeout. The [TA review tests](backend/internal/api/review_queue_test.go) cover ownership and publish refusal. The [README](README.md) cites the product owner FAQ. |
| 6 | Checker and first eval | 10 | 10 | The [checker commands](README.md#checker-and-evaluation), [Dockerfile](Dockerfile.checker), [byte-identical published dataset](eval/dev-set/), [real-model results](eval/runs/real-model/), and [five team fixtures](eval/team-cases/) are present. The unchanged evaluator re-scored the real predictions. |
| 7 | Tests first, one part per commit | 5 | 3 | Commits `2e9b526` and `71a7083` include relevant tests. The latter combines model calls and guardrails. |
| 8 | AI log | 5 | 5 | [AI-LOG.md](AI-LOG.md) records tools, changed approaches, rejected shortcuts, and model cost arithmetic. |
| | **Total** | **100** | **86** | |

## What we did not manage

- Public deployment and a recording of the deployed flow.
- The real run had one wrongful deduction and 67.6% recall.
- A published `pa3` tag and its CI run.
