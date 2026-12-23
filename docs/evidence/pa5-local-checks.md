# PA #5 local checks

On 23 December 2026 ICT, the project owner ran the following commands on the uncommitted `feat/pa5-handover` working tree and shared their terminal output. This file records that output; it is not CI or public-deployment evidence.

## Quality gate

Command: `make check` from the repository root.

Reported result: exit 0. `go vet ./...`, frontend ESLint, frontend Prettier check, `go build ./...`, `next typegen && tsc --noEmit`, backend `go test ./...` and frontend `vitest run` all completed. The frontend reported one passing test file with one passing test. The output did not show whether `PA4_TEST_DATABASE_URL` was set for this run.

## PostgreSQL integration

Commands: `docker compose up -d --wait postgres`, then `go test ./internal/api -run TestPostgresHumanGate -v` from `backend/` with `PA4_TEST_DATABASE_URL` pointing to the local Compose PostgreSQL service.

The container reported Healthy. The test output included:

```text
=== RUN   TestPostgresHumanGate
--- PASS: TestPostgresHumanGate (0.13s)
PASS
ok   github.com/DoubleHo05/LeetCpp/backend/internal/api  0.406s
```

The test creates and drops a separate schema. These checks do not verify a public URL, deployed commit, observability, model spend, load throughput or the six-step PA #5 walkthrough.

## Expanded gate after Publish, review and counted-submission fixes

On 23 December 2026 ICT, `docker compose up -d --wait postgres` reported the local PostgreSQL container Healthy. The expanded `TestPostgresHumanGate` ran with `PA4_TEST_DATABASE_URL` pointing to that service and passed. It now checks refusal before the deadline, review deductions from constraints, the counted submission among older, latest-before-deadline and late records, published deductions, appeals and audit.

```text
=== RUN   TestPostgresHumanGate
--- PASS: TestPostgresHumanGate (0.13s)
PASS
ok  github.com/DoubleHo05/LeetCpp/backend/internal/api  0.595s
```

`make check` then passed with `PA4_TEST_DATABASE_URL` set, so the PostgreSQL test also ran as part of the full quality gate. These are local checks on the uncommitted working tree, not public-deployment evidence.

## Frontend behavior checks

The new `frontend/app/page.pa5.test.tsx` exercises the visible before/after Publish change during polling, deduction evidence, rejected and accepted appeal displays, account switching during an in-flight poll, and the TA review payload. On 23 December 2026 ICT, `pnpm test` passed with two files and six tests. The full `make check` also passed with `PA4_TEST_DATABASE_URL` set and reported the same frontend result. These UI tests use controlled HTTP responses and do not claim a public walkthrough.

## Load image and log changes

On 23 December 2026 ICT, `docker build -t leetkob-pa5-load ./load` exited 0 and tagged image `leetkob-pa5-load:latest` (image ID `f22b58eb2329`). No public load run was performed. After adding `submission_id` stage logs to the API, worker and model judge, `make check` passed with `PA4_TEST_DATABASE_URL` set. The local gate does not prove that deployed logs are searchable or that a trace viewer, dashboard or alert exists.

## TA code access and observability plan

The TA review UI now fetches the selected submission and shows numbered code lines so the TA can cite a matching evidence line. The submission API returns `code` to the owning class's TA or an admin, omits it from student responses, and returns 404 to an unrelated class's TA. In-memory, PostgreSQL and frontend checks cover these cases. The [observability runbook](../observability/pa5-runbook.md) contains deployable queries and alert conditions, but no public monitoring service has been configured or verified from this local check.

On 23 December 2026 ICT, `git diff --check` and `make check` exited 0 with `PA4_TEST_DATABASE_URL` set; the frontend run reported two files and six tests. Because Go can cache test results, `go test ./internal/api -run TestPostgresHumanGate -count=1 -v` was also run against the local Compose PostgreSQL service and passed. The first uncached attempt from the restricted sandbox could not reach local port 54329; rerunning with the allowed local-network permission passed. No public database was accessed.
