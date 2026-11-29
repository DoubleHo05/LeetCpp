# PA#3 submission evidence

## Deployment and demo accounts

Public deployment and recording are pending. The TA and student flow has been verified
locally with PostgreSQL, a separate worker process, and the official sort-merge inputs.
Use demo accounts only on a deployment with synthetic data.

| Role | Name | Class | Bearer token |
|---|---|---|---|
| Admin | Admin | A and B | `admin-token` |
| TA | Alice | A | `ta-class-a` |
| TA | Bob | B | `ta-class-b` |
| Student | Student 1 | A | `student-1` |
| Student | Student 2 | A | `student-2` |

Generate the JSON upload with `python3 tests/pa3_flow.py --lab-json`. Create a lab
as TA Alice. Open its ID as Student 1 and submit `s01.cpp`, `s04.cpp`, and
`s09.cpp` under `eval/dev-set/solutions/sort-merge/`. Refresh each submission
until its status is judged. Reopen the lab as TA Alice and load the review queue.
Check that TA Bob gets 404. Before Publish, students see only their test results.
The public walkthrough should use the real-model worker with a capped provider key.
[Product-owner FAQ-08](https://github.com/tkob-team/LeeTKOB-FAQ/blob/main/FAQ.md#faq-08)

## CI and checker

The `pa3` tag and its CI run are pending. The workflow also runs on the
`codex/pa3-completion` branch to verify `make check`, the nine Docker isolation
fixtures, the separate-process PostgreSQL walkthrough, and the official
model-off eval before deployment. [Workflow](.github/workflows/ci.yml)

From the repository root:

```bash
docker build -f Dockerfile.checker -t leetkob-checker .
docker run --rm --network none --memory 256m --pids-limit 64 -e MODEL_OFF=1 \
  --mount "type=bind,src=$PWD/eval/dev-set,dst=/data,readonly" \
  leetkob-checker /data /dev/stdout > /tmp/leetkob-offline.jsonl
node eval/dev-set/eval.mjs --data eval/dev-set --predictions /tmp/leetkob-offline.jsonl
```

## Evaluation artifacts

The [model-off run](eval/runs/model-off) covers all 102 published pairs with zero
wrongful deductions. The [real-model run](eval/runs/real-model) covers the same pairs
and contains the [predictions](eval/runs/real-model/predictions.jsonl),
[official evaluator report](eval/runs/real-model/report.txt), and
[provider call log](eval/runs/real-model/model-calls.jsonl). Gemini 3.5 Flash-Lite
returned responses for all 47 semantic pairs. The unchanged evaluator reported
**1 wrongful deduction**, **67.6% recall (25/37)**, and **12.7% unsure (13/102)**.
The call log includes one rate-limited attempt and one repeated successful pair
after resuming. Five [team cases](eval/team-cases) use the published directory
and label format.

## Proposed hosting

Use the `codex/pa3-completion` branch until it is merged. Select it in Render
and set it as the production branch in the Vercel project's environment settings
so the grader gets a public URL. Once both services are live, open the Vercel URL
in a signed-out browser and verify that the API's `/healthz` returns HTTP 204.

| Component | Target | Configuration |
|---|---|---|
| Next.js | Vercel project | Import this repository with root directory `frontend`. Set `API_BASE_URL` to the public HTTPS API origin. |
| Go API | Render web service | Root directory `backend`, native Go runtime, build command `go build -o leetkob-api ./cmd/api && go build -o leetkob-migrate ./cmd/migrate`, start command `./leetkob-migrate && exec ./leetkob-api`, health path `/healthz`. |
| Database | Render Postgres | Use the internal database URL for the API. Use the TLS-enabled external URL from the worker and allowlist the worker's IP. |
| Worker | This Mac with Colima for the initial walkthrough | Build `Dockerfile.sandbox` on the host and run `go run ./cmd/worker` from `backend` under a process supervisor with `DATABASE_URL` and `MODEL_API_KEY` in its secret environment. |

The worker needs a Docker engine capable of creating a fresh sandbox container for
each test. It can run against Colima for the initial walkthrough. The demo also
needs the Mac to stay awake with Docker and the worker running, or an always-on
Linux worker, through the grading period. [Vercel monorepo settings](https://vercel.com/docs/monorepos) ·
[Render Go runtime](https://render.com/docs/native-runtimes) ·
[Render Postgres connections](https://render.com/docs/postgresql-creating-connecting) ·
[Docker on Render](https://render.com/docs/docker)

### Start the Mac worker

In the repository root, create `.env.pa3-worker` with the Render Postgres
**external** connection URL and the capped Gemini key. Use a TLS-enabled DB URL
and put the key under `MODEL_API_KEY`. This file is ignored by Git. Limit the
database's external network access to the Mac's public IP.

```bash
docker build -f Dockerfile.sandbox -t leetkob-sandbox:latest .
(cd backend && go build -o /tmp/leetkob-pa3-worker ./cmd/worker)
(
  set -a
  . ./.env.pa3-worker
  set +a
  unset MODEL_OFF
  caffeinate -i /tmp/leetkob-pa3-worker
)
```

Keep the Mac on power, with its lid open and Docker and the worker running while
the demo is being graded. Once the public walkthrough passes, add the deployment
and recording links here, tag that revision `pa3`, and check the GitHub Actions
run for the tag before packaging the ZIP.
