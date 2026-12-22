# Workspace and appeals API

Workspace routes use the existing demo bearer account. `GET /workspace` returns the role, classes and visible lab summaries. Admin sees all labs, TA sees assigned classes and students see labs already open in their enrolled classes. `GET /labs/{labId}/my-submissions` returns the authenticated student's submissions for the selected lab. TA and Admin can use `GET /labs/{labId}/staff-submissions` to list submission metadata and `GET /labs/{labId}/staff-submissions/{submissionId}` to read a file as source text. TA access is limited to assigned classes. Other roles receive 403 and a submission outside the selected lab returns 404.

`GET /submissions/{submissionId}` shows judge results before Publish. After Publish the owning student also gets the total and confirmed deduction details. The review queue remains a staff endpoint. [FAQ-08](https://github.com/tkob-team/LeeTKOB-FAQ/blob/main/FAQ.md#faq-08)

| Endpoint | Caller and result |
| --- | --- |
| `POST /verdicts/{verdictId}/appeal` | Owning student, with `{"explanation":"..."}`. A positive, reviewed deduction can be appealed once within seven days of publication. Returns 201 and status `pending`. |
| `GET /labs/{labId}/appeals` | A student sees only their own appeals. The lab's TA and the admin can read the lab queue. |
| `POST /appeals/{verdictId}/decision` | TA assigned to the lab's class, with `{"decision":"accepted","reason":"..."}` or `rejected`. Returns 200 with status. Acceptance removes the deduction in the same transaction that records the author, time, reason and original deduction. |

Unauthenticated requests return 401. An incorrect role returns 403. A verdict or appeal outside the caller's scope returns 404 (`appeal-target-not-found`). An unpublished or expired deduction returns 409 (`appeal-window-closed`). Another appeal for the same deduction returns 409 (`appeal-already-exists`), and an attempt to decide a settled appeal returns 409 (`appeal-already-decided`). Invalid payloads return 400. [FAQ-13](https://github.com/tkob-team/LeeTKOB-FAQ/blob/main/FAQ.md#faq-13) · [FAQ-14](https://github.com/tkob-team/LeeTKOB-FAQ/blob/main/FAQ.md#faq-14)

Apply schema migration `003_workspace_appeals.sql` with the existing `go run ./cmd/migrate` command before starting the API. Labs published before migration retain their marks. Their original publication time is unknown, so they do not open a new appeal window.
