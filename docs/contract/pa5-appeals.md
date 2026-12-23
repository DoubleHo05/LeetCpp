# PA #5 published deductions and appeals

`POST /labs/{labId}/publish` requires the lab deadline to have passed and the review queue to be clear. Before `closesAt`, it returns HTTP 409 with problem type `submission-window-open`; it does not expose marks or set `published`. Once the deadline has passed, pending judging or review still returns HTTP 409 with type `unreviewed-verdicts-remain`.

`POST /verdicts/{verdictId}/review` takes `{"verdict":"pass"|"violation","reason":"...","evidence":[{"line":2,"text":"code at line 2"}]}`. The TA must choose `pass` or `violation`, including for `unsure`. A violation uses the deduction configured on its constraint; the endpoint rejects a client-supplied `deduction`. When changing `unsure` or `pass` to `violation`, the TA must cite at least one line that matches the stored submission code. Submitted evidence for any violation must match the code. Invalid decisions or evidence return HTTP 400 `validation-failed`.

The owning class's TA or an admin can read the full `code` field in `GET /submissions/{submissionId}` to inspect an `unsure` verdict and select an evidence line. The student response omits `code`; an unrelated class's TA receives 404.

The student reads `GET /submissions/{submissionId}` with a Bearer token. Another student's submission returns 404. Before the lab is published, the response contains judge status and results but omits `deductionApplied`, `score`, `deductions` and `appeals`. After publication, it includes the total deduction, a mark out of 10, an array of confirmed nonzero deductions and the student's appeals. A non-accepted judge result has mark 0. Each deduction has `verdictId`, `constraintId`, `constraintText`, `amount`, `evidence` (`line` and `text`) and `reason`. The response uses `Cache-Control: private, no-store`.

Students appeal a specific published deduction with `POST /verdicts/{verdictId}/appeals` and JSON `{"explanation":"..."}`. The explanation must be nonblank and at most 2000 characters. Only the submission owner may appeal, once per deduction, within seven days of Publish. An accepted appeal removes the deduction; a rejected appeal remains closed. The student sees the decision reason, deciding user and revised mark when the submission response refreshes.

The owning class's TA lists pending requests with `GET /labs/{labId}/appeals` and decides one with `POST /appeals/{appealId}/decision` and JSON `{"decision":"accepted"|"rejected","reason":"..."}`. A decision reason is required. PostgreSQL writes an audit row for submission and decision, recording the actor, time, reason, old/new deductions and old/new marks.

| Condition | HTTP | Problem `type` |
| --- | ---: | --- |
| Missing or invalid Bearer token | 401 | `unauthenticated` |
| Wrong role | 403 | `role-not-allowed` |
| Another student's deduction, another class's appeal, or unknown ID | 404 | `deduction-not-found` or `appeal-not-found` |
| Blank or oversized explanation, decision or reason | 400 | `validation-failed` |
| Lab not published | 409 | `lab-not-published` |
| Seven-day window passed | 409 | `appeal-window-closed` |
| Deduction already appealed | 409 | `appeal-already-exists` |
| Verdict is not a confirmed positive deduction | 409 | `deduction-not-appealable` |
| Appeal already decided | 409 | `appeal-already-decided` |

The local `make check` passed with the in-memory API tests. The PostgreSQL integration test passed separately with `PA4_TEST_DATABASE_URL` on a disposable local schema. The public walkthrough is pending; local results are not claimed as deployed evidence.
