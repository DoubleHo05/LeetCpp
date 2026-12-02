# PA04

## CI and marking

The PR workflow generates fresh predictions with the real checker for the
published dev set and team cases. Both jobs call the original evaluator and
propagate its exit status. The model key is supplied through the repository's
Actions secret. Fork pull requests lack the secret and fail the model step.
A maintainer can review the changes and run them from a branch in this
repository to get the real-model result. [Workflow](.github/workflows/ci.yml)

The marking checker needs access to `generativelanguage.googleapis.com` and
the `MODEL_API_KEY` supplied through the separate `marking.env`.
[Marking command](README.md#pa-4-marking-command) ·
[Tag CI](https://github.com/DoubleHo05/LeetCpp/actions/workflows/ci.yml?query=branch%3Apa4)

The saved passing dev-only run used about **USD 0.02099** at the checker’s
configured token rates. The local red baseline was `8d4e8ab`, and the checker
fix was `0bb5153`. [Passing run audit](eval/runs/pa4-0bb5153/model-calls.jsonl)

The public checks for [PR #8](https://github.com/DoubleHo05/LeetCpp/pull/8)
show that the team-case evaluator passed on `b4dde0d` and that the dev-set job
stopped at Generate predictions. On `e00aa94`, both model jobs stopped at
Generate predictions and the separate `checks` job passed. The GitHub API
reported the PR as mergeable with state `unstable`. Enforcement of the eval
checks as required checks, a PR blocked by the evaluator's score, and a
combined CI model cost remain unverified.
[First PR run](https://github.com/DoubleHo05/LeetCpp/actions/runs/46858819748) ·
[Retry PR run](https://github.com/DoubleHo05/LeetCpp/actions/runs/46861398719)

The submission tag run at `32aa032` passed `checks` and failed both eval jobs.
[Submission tag run](https://github.com/DoubleHo05/LeetCpp/actions/runs/46903770053)

The checker image built locally and wrote 102 valid JSONL predictions in a
network-disabled model-off rehearsal. The original evaluator reproduced the
saved real-model result below. The live marking credential and timing still
need verification.

## Local verification

`make check` passed in a clean scratch checkout. The separate-process API and
worker walkthrough passed with disposable PostgreSQL and the local Docker
sandbox. It checked that the TA's deduction was absent before Publish, that
the owner saw both a three-point and a zero-point published deduction on the
respective submissions afterward, and that another student received 404.
[Walkthrough](tests/pa3_flow.py)

The hosted PA03 walkthrough was recorded at `e29e264`. The current PA04
deployment revision and availability have not been verified.
[PA03 hosting evidence](https://github.com/DoubleHo05/LeetCpp/blob/e29e264/PA3.md)

The five offline guardrail tests each detected an intentional regression in a
disposable source copy. The tests caught accepting a duplicate constraint
field, accepting nonmatching evidence, omitting the deadline, allowing a call
past the lab cap, and setting a deduction on the judge's verdict. The source
copy was discarded after verification. [Tests](backend/internal/modeljudge/)

## Where we stop it

A student bears the cost of an incorrect deduction. The TA must then explain
or reverse it. The PA03 real-model dev run recorded one wrongful deduction
among 65 compliant pairs and caught 25 of 37 violations. These are baseline
measurements. The PA04 held-out result will come from the lecturer's run.
[PA03 evaluator output](eval/runs/real-model/summary.json)

The dev evaluator compares verdicts and evidence to labelled pairs. Before
publication, the TA reviews every violation, every unsure verdict and a
server-selected sample of passes. For each lab, the server ranks pass verdict
IDs using a hash of the lab and verdict IDs and selects the lowest-ranked
10%, rounded up. Reviewing a verdict does not change its rank. New verdicts
can change the sample while submissions are still being judged.

The API test creates 11 passes, one violation and one unsure verdict. The TA
reviews four items instead of thirteen. That saves nine reviews, and a missed
violation among those nine passes could escape detection. Requiring a TA at
every verdict would give up those savings. Publish is the point where the TA
finalizes the lab. The API checks that judging has finished and that every
queued verdict has been reviewed before it changes the publication state.
The test calls Publish directly as a student (403), a TA from another class
(404), and the class TA before and after completing review (409 then 200).
[API test](backend/internal/api/human_gate_test.go)

An owning student's submission response omits the deduction before Publish.
After Publish, the response and student view show the total of the TA-reviewed
deductions for that submission. The regression test sets a 2.5-point deduction,
checks that an owning student cannot see it before Publish, and checks that the
same student sees 2.5 points afterward. It initially failed on the original
response and passed after the change. The updated PostgreSQL handler test
passed three times on a disposable local PostgreSQL 18.6 instance.
[In-memory test](backend/internal/api/human_gate_test.go) ·
[PostgreSQL test](backend/internal/api/postgres_human_gate_test.go)

### PostgreSQL integration result

PostgreSQL 17.12 passed three consecutive runs of the HTTP handler and
database integration test at commit `957cf9e`. Each run applied the embedded
migrations to a new schema and processed one queued job through the PostgreSQL
store. The four review items comprised two of eleven passes, one unsure verdict
and one violation. Publish returned 409 while judging was pending and before
each remaining review, 403 for the student and 404 for the other TA. After the
class TA received 200, the database held a published lab with nine unsampled
passes still marked unreviewed. The test supplies verdicts at job completion.
It exercises the API handlers and database without compiling C++ or calling
the model. [Integration test](backend/internal/api/postgres_human_gate_test.go)

From `backend/`, set `PA4_TEST_DATABASE_URL` to a disposable local PostgreSQL
database and run `go test -v -count=3 -run '^TestPostgresHumanGate$' ./internal/api`.

## Repeated dev-set evaluation

All three local runs used the published dev set, the same checker binary built
from `8d4e8aba78457dbfaac84a1e046d6127cfd2c33e`, and Gemini 3.5 Flash Lite.
Each run produced predictions for all 102 pairs. Hard rules decided 55 pairs
per run. The other 47 went to Gemini, with 141 distinct provider request IDs
across the three runs. Run 3 resumed after 41 saved predictions following a
connection failure. The failed request was retried.

| Run | Wrongful deductions | Recall | Unsure rate | Gate |
| --- | ---: | ---: | ---: | --- |
| [1](eval/runs/pa4-8d4e8ab/run-1/) | 0 | 23/37 (62.16%) | 15/102 (14.71%) | Fail |
| [2](eval/runs/pa4-8d4e8ab/run-2/) | 1 | 23/37 (62.16%) | 15/102 (14.71%) | Fail |
| [3](eval/runs/pa4-8d4e8ab/run-3/) | 1 | 21/37 (56.76%) | 16/102 (15.69%) | Fail |

**7 of 102 pairs changed verdict** at least once. Comparing the verdict for
each (solution, constraint) pair gave 4 changes between runs 1 and 2, 4 between
runs 2 and 3, and 6 between runs 1 and 3. Recall ranged from **56.76% to
62.16%** and the unsure rate from **14.71% to 15.69%**. All three runs met the
20% unsure ceiling and fell below the 90% recall threshold. Only run 1 met
the zero-wrongful-deductions threshold.

### Error analysis of the three baseline runs

The evaluator missed 14, 14 and 16 violations in runs 1, 2 and 3. Of these
44 observations, 42 ended in `unsure`. The saved verdicts do not distinguish
model uncertainty from rejection by the schema or evidence validator. Run 1
also flagged a sorting violation but cited function declarations instead of
the operations that proved it. Run 3 passed a container-backed solution on a
constraint requiring the program to allocate and grow its own storage.

| Constraint | Misses in runs 1 / 2 / 3 | What the checker needed to establish |
| --- | --- | --- |
| Binary search C2 | 4 / 4 / 4 | Which operations narrow the search interval |
| Merge sort C2 | 5 / 5 / 5 | Which operations actually sort the data |
| Euclid C2 | 3 / 3 / 2 | How each step computes the next pair |
| Dynamic array C2 and C3 | 1 / 1 / 3 | Who owns the allocation, how it grows and when it is freed |
| Reverse words C2 | 1 / 1 / 2 | Where the output characters are written |

Both wrongful deductions involved the same in-place reversal. The cited lines
showed input read into a string and modified in that same string. A separate
constraint banned the library operation. Its use did not prove that the
program built a second buffer.

Commit `0bb5153` sends each nonblank source line as a numbered JSON evidence
record, preserving its original line number and indentation. The judge asks
the model to trace executed operations and assess only the current constraint.
The validator still checks every cited line against the submission.

### Dev-set result after the checker change

One local Gemini 3.5 Flash Lite run on `0bb5153` produced 102 predictions.
The published evaluator returned **PASS** with **0 wrongful deductions** on
65 compliant pairs, **100% recall (37/37)** and **0% unsure (0/102)**.
The checker resumed after one provider HTTP 503 with seven predictions already
saved. The audit records 47 distinct successful provider request IDs and 55
hard-rule decisions. Re-scoring the saved predictions reproduced the result.
The three-run variability measurements above apply to the earlier checker.
[Predictions and provider audit](eval/runs/pa4-0bb5153/)

On December 2, a fresh run on `e00aa94` initially stopped at its first semantic
pair after four attempts. The team resumed it from its checkpoint using the
same `marking.env` prepared for submission. The completed run produced 102
predictions and passed with **0 wrongful deductions, 100% recall and 0%
unsure**. The audit verified 47 distinct successful Gemini request IDs and
55 hard-rule decisions. Successful requests represented **USD 0.02070** at
the checker's configured rates. [Marking credential rehearsal](eval/runs/pa4-e00aa94/run-1/)

Commit `244d8d0` spaces CI model requests nine seconds apart and resumes from
the checkpoint after rate limiting, HTTP 503, or a deadline error. It retains
the evaluator's exit status and the separate jobs for both datasets.
[PR verification run](https://github.com/DoubleHo05/LeetCpp/actions/runs/46905553158)

### Three runs on the submission checker

All three runs used the same binary built from `e00aa94`. Subsequent commits
change the CI wrapper and submission documents. Each run has 102 predictions,
47 distinct Gemini response IDs and 55 hard-rule decisions.

| Run | Wrongful | Recall | Unsure | Estimated dev-set cost |
| --- | ---: | ---: | ---: | ---: |
| [1](eval/runs/pa4-e00aa94/run-1/) | 0 | 37/37 (100%) | 0/102 (0%) | USD 0.02070 |
| [2](eval/runs/pa4-e00aa94/run-2/) | 0 | 37/37 (100%) | 0/102 (0%) | USD 0.02085 |
| [3](eval/runs/pa4-e00aa94/run-3/) | 0 | 37/37 (100%) | 0/102 (0%) | USD 0.02058 |

**0/102 pairs changed verdict** across the three runs. The recall range was
**100%–100%** and the unsure range was **0%–0%**. The cost estimates are from
successful model responses on the dev set.
