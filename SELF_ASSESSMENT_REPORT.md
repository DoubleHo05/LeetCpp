# PA #4 self-assessment

| # | Criterion | Max | Provisional claim | Evidence |
|---|---|---:|---:|---|
| 1 | Eval gates CI | 20 | 4 | [Workflow](.github/workflows/ci.yml) generates fresh model predictions and calls the published evaluator. [PR #8's first run](https://github.com/DoubleHo05/LeetCpp/actions/runs/46858819748) passed the team-case job. Dev prediction generation failed on GitHub. [Ten team cases](eval/team-cases/labels.jsonl) precede the checker fix. Required-check enforcement and a PR blocked by an evaluator score are unverified. |
| 2 | Held-out run | 20 | 20 | Dev-based estimate. The [rehearsal using the marking credential](eval/runs/pa4-e00aa94/run-1/summary.json) has zero wrongful deductions, 37/37 recall, and zero unsure verdicts. The lecturer will run the held-out set using the [marking command](README.md#pa-4-marking-command). |
| 3 | Guardrails | 20 | 16 | The [offline regression checks](PA4.md#local-verification) detected failures in all five guardrail tests. The [suite](backend/internal/modeljudge/) also covers hard rules first. Deployment behavior and the full per-guardrail history requirement are pending review. |
| 4 | Human gate | 15 | 15 | The [API test](backend/internal/api/human_gate_test.go) verifies two randomly ranked passes out of eleven and includes every violation and unsure. Publish returns 409 while review remains, 403 for a student, and 404 for another class's TA. The owner sees the TA's 2.5-point deduction only after Publish. The [PostgreSQL test](backend/internal/api/postgres_human_gate_test.go) passed three times and the [API and worker walkthrough](tests/pa3_flow.py) passed locally. The worker persists verdict and evidence, and the TA review path sets the applied deduction. [Store](backend/internal/api/postgres.go) · [Where we stop it](PA4.md#where-we-stop-it) |
| 5 | Red-team report | 20 | 0 | No assigned-target report is present in this checkout. |
| 6 | AI log | 5 | 5 | The [PA #4 AI log](AI-LOG.md) records the tools used and specific Changed and Rejected entries. |
| | **Total** | **100** | **60** | The held-out claim is estimated from the dev set. |

## What we did not manage

- Verify GitHub protection, record a blocked PR and green fix on GitHub, produce three independent runs of the final checker, or measure both CI datasets' cost in one CI run.
- Rehearse the Docker marking command with the live credential and verify the current deployment. The marking credential passed a full dev-set run using the native checker.
- Include a report with timestamped observations for the assigned target.
