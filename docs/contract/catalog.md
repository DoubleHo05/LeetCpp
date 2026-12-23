# Lab and submission browsing

`GET /labs` requires a bearer token and returns `{"items": [...]}`. Each item has `id`, `classId`, `title`, `opensAt`, `closesAt`, and `published`. A TA sees labs in their classes, a student sees labs in their classes after `opensAt`, and an admin sees all labs. The list omits statements, test cases, and constraints. An unknown token receives 401.

`GET /labs/{labId}/submissions` returns `{"items": [...]}` for a student, sorted by submission time newest first. Each item has `id`, `filename`, `status`, optional `result`, and `createdAt`. It contains only that student's submissions and omits code, verdicts, deductions, and scores. An unknown token receives 401, a non-student receives 403, and an inaccessible lab receives 404.

Both responses use `Cache-Control: private, no-store`. The existing ID lookup endpoints remain available for direct links and recovery.
