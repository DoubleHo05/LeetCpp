# LeetCpp

> A grading-support platform for introductory C++ programming assignments.

## 1. Overview

LeetCpp helps teaching assistants (TAs) review and grade student submissions for programming assignments.

For an introductory C++ Sorting lab, TAs need to verify that students follow the assignment's constraints, such as implementing merge sort rather than using `std::sort` or another prohibited algorithm.

Manually reviewing submissions is time-consuming and repetitive. LeetCpp aims to streamline this process through automated compilation, test execution, constraint checking, and human review.

### Key features

- **Submission management:** Students submit their C++ solutions and receive compilation and test results.
- **Automated constraint checking:** Evaluate submissions against TA-defined assignment constraints using hard rules and LLM-assisted semantic analysis.
- **TA review workflow:** TAs review violations and uncertain results before publishing marks.
- **Appeals:** Students can appeal published results, and TAs can accept or reject appeals with a reason.
- **Evaluation and quality assurance:** Automated evaluation ensures that the constraint checker meets defined accuracy requirements.

## 2. Technology Stack

| Component | Technology |
|---|---|
| Frontend | Next.js, React, TypeScript |
| Frontend package manager | pnpm |
| Backend | Go |
| Backend dependency management | Go Modules |
| Database | PostgreSQL |
| Local development | Docker Compose |
| Submission sandbox | Isolated Docker containers |
| CI/CD | GitHub Actions |

Technology versions and additional dependencies are defined in their respective project configuration files.

## 3. Architecture

LeetCpp separates the frontend, backend, and submission execution environment.

| Component | Responsibility |
|---|---|
| Frontend | User interface for students, TAs, and administrators |
| Backend API | Authentication, authorization, business logic, and application APIs |
| Database | Persistent storage for users, classes, labs, submissions, reviews, and appeals |
| Worker | Processes submission jobs and coordinates execution |
| Sandbox | Compiles and executes untrusted student code in an isolated environment |

The submission execution environment must be isolated from the application infrastructure. Student code must not have access to application secrets, host resources, or external networks.

## 4. Getting Started

### Prerequisites

Install the following tools:

- Git
- Node.js (version specified in project configuration)
- pnpm
- Go (version specified in `go.mod`)
- Docker
- Docker Compose

### Clone the repository

```bash
git clone https://github.com/DoubleHo05/LeetCpp.git
cd LeetCpp
```

### Configure environment variables

Create your local environment file:

```bash
cp .env.example .env
```

Configure the required values in `.env`.

Never commit `.env` or expose its secrets.

### Install dependencies

Frontend:

```bash
cd frontend
pnpm install
```

Backend:

```bash
cd backend
go mod download
```

### Run the PA#3 prototype locally

From the repository root, build the sandbox image and start PostgreSQL.

```bash
docker build -f Dockerfile.sandbox -t leetkob-sandbox:latest .
docker compose up -d --wait postgres
export DATABASE_URL='postgres://leetkob:leetkob-local@127.0.0.1:54329/leetkob?sslmode=disable'
(cd backend && go run ./cmd/migrate)
(cd backend && go run ./cmd/api)
```

In a second terminal, set the same `DATABASE_URL` and start the worker from `backend/`. Use
`MODEL_OFF=1 go run ./cmd/worker` for a local walkthrough without a provider. For the real
model, load a capped `MODEL_API_KEY` in that terminal and run `go run ./cmd/worker`.
The trusted worker needs the host Docker CLI and engine.

Start Next.js from `frontend/` with `pnpm dev`. Its server forwards API requests to
`http://127.0.0.1:8080` by default. Set `API_BASE_URL` to change that destination.
Generate the official sort-merge lab JSON for the TA upload with:

```bash
python3 tests/pa3_flow.py --lab-json > /tmp/leetkob-sort-merge.json
```

Use the demo accounts in [PA3.md](PA3.md). Students see the aggregate judge result and
each test's status before publication. Constraint recommendations and evidence remain
in the TA review queue. [Product-owner FAQ-02](https://github.com/tkob-team/LeeTKOB-FAQ/blob/main/FAQ.md#faq-02) ·
[FAQ-08](https://github.com/tkob-team/LeeTKOB-FAQ/blob/main/FAQ.md#faq-08)

## 5. Development and Quality Checks

Every check runs with one documented command. The commands are identical on
your machine and in CI — if `make check` is green locally, CI is green.

| Check | Command | What it runs |
|---|---|---|
| Lint | `make lint` | `go vet ./...` (backend), `pnpm lint` (frontend) |
| Format check | `make format-check` | `gofmt -l` (backend), `pnpm format:check` (frontend) |
| Type check | `make typecheck` | `go build ./...` (backend), `pnpm typecheck` (frontend) |
| Tests | `make test` | `go test ./...` (backend), `pnpm test` (frontend) |

**Unified quality-check command:** `make check` (from the repository root).
It runs lint, format check, type check, and tests, in that order. Run it
before every push. CI runs exactly `make check` on every pull request.

A fresh clone is green after the Getting Started steps above:

```bash
make check
```

## 6. Environment Variables and Secrets

All required environment variables must be documented in `.env.example` without actual secret values.

- Store local credentials in `.env`.
- Never commit `.env` or other files containing secrets.
- Validate required configuration when the application starts.
- Never expose model API keys or application secrets to the submission sandbox.

## 7. AI Model Usage

The LLM is used for semantic constraint checking when deterministic rules cannot establish whether a submission satisfies a constraint.

The model returns:

- `pass`
- `violation`
- `unsure`

Each result must include supporting code evidence where applicable. The model does not determine deduction amounts.

### Model and estimated cost

The worker and checker use Gemini 3.5 Flash-Lite. At standard text rates of $0.30 per
million input tokens and $2.50 per million output tokens, a call with 800 input and
50 output tokens costs `(800 × 0.30 + 50 × 2.50) / 1,000,000 = $0.000365`. A lab of 80
submissions costs about **$0.0292** for one semantic constraint per submission, or
**$0.0584** for two. The figures are estimates. The call log records actual provider
token usage, including billed reasoning when reported as output. Hard-rule decisions
make no model calls. [Gemini API pricing](https://aistudio.google.com/docs/pricing#gemini-3.5-flash-lite)

Configure the team's USD 15 monthly provider spending limit before enabling the real
model for the public demo. Set `MODEL_API_KEY` only for the trusted worker or a private
checker run. Unit tests use fake responses.

### Checker and evaluation

#### PA #4 marking command

The checker contacts only `generativelanguage.googleapis.com` for model calls.
Set `MARKING_ENV` to the absolute path of the separately submitted `marking.env`
outside the repository. That file supplies the dedicated `MODEL_API_KEY`.
With `DATASET_DIR` set to the absolute input directory and `OUTPUT_DIR` set to a
fresh writable absolute directory accessible to Docker, run from the repository root:

```bash
docker build -f Dockerfile.checker -t leetkob-checker .
mkdir -p "$OUTPUT_DIR"
docker run --rm --env-file "$MARKING_ENV" \
  --mount "type=bind,src=$DATASET_DIR,dst=/data,readonly" \
  --mount "type=bind,src=$OUTPUT_DIR,dst=/out" \
  leetkob-checker /data /out/predictions.jsonl /out/model-calls.jsonl
```

Give the evaluator `OUTPUT_DIR/predictions.jsonl`. The call audit is written
beside it. Keep the marking credential outside Git and the submission archive.
The live PA #4 evidence is collected in [PA4.md](PA4.md).

#### Offline smoke test and PA #3 baseline

From the repository root:

```bash
docker build -f Dockerfile.checker -t leetkob-checker .
docker run --rm --network none --memory 256m --pids-limit 64 -e MODEL_OFF=1 \
  --mount "type=bind,src=$PWD/eval/dev-set,dst=/data,readonly" \
  leetkob-checker /data /dev/stdout > /tmp/leetkob-offline.jsonl
node eval/dev-set/eval.mjs --data eval/dev-set --predictions /tmp/leetkob-offline.jsonl
```

The official evaluator reports zero wrongful deductions, 40.5% recall, and 46.1% unsure
in the offline run. It exits with code 1 because semantic constraints intentionally
remain unsure in this mode. The recorded artifacts are in
[`eval/runs/model-off/`](eval/runs/model-off/). The course archive is copied byte for
byte from commit `552c811db2d35a23d641bc4fdffc1ac120be1a28`. Team fixtures live in
[`eval/team-cases/`](eval/team-cases/). [Published course dev set](https://github.com/fithcmus/awad-leetkob-eval/tree/552c811db2d35a23d641bc4fdffc1ac120be1a28)

With a capped `MODEL_API_KEY` already set in a private environment, run the same checker
without `MODEL_OFF`:

```bash
mkdir -p eval/runs/real-model
(cd backend && go run ./cmd/checker ../eval/dev-set \
  ../eval/runs/real-model/predictions.jsonl ../eval/runs/real-model/model-calls.jsonl)
node eval/dev-set/eval.mjs --data eval/dev-set \
  --predictions eval/runs/real-model/predictions.jsonl \
  --json eval/runs/real-model/summary.json | tee eval/runs/real-model/report.txt
```

The [recorded Gemini run](eval/runs/real-model/) has 102 predictions. The unchanged
evaluator reported 1 wrongful deduction, 67.6% recall, and 12.7% unsure. The audit
log covers all 47 semantic pairs and records the interrupted request and retry.
PA#3 has no numerical eval threshold. The report retains the original results.

If the provider rate-limits a run, repeat the checker command with
`CHECKER_RESUME=1 CHECKER_MODEL_INTERVAL=6s` against the same dataset and the same
prediction and call log paths. It keeps written predictions and appends the remaining
pairs and call attempts. Run the evaluator after the checker exits successfully.

## 8. Continuous Integration

The workflow in `.github/workflows/ci.yml` runs `make check` on every pull
request and on every push to `main`. A red check blocks the merge.

To make CI actually refuse a bad merge, enable branch protection on `main`
(GitHub → Settings → Branches → Branch protection rule):

1. Require a pull request before merging.
2. Require status checks to pass before merging; required check: **`checks`**.
3. Do not allow bypassing the above settings for administrators.

Nothing is pushed straight to `main` once protection is on.

Evidence of the gate biting:

- **Red check that stopped a merge:** [PR #1](https://github.com/DoubleHo05/LeetCpp/pull/1)
  — commit `b0bb518` went red on the `checks` status
  ([run 41311559092](https://github.com/DoubleHo05/LeetCpp/actions/runs/41311559092),
  `failure`, 2026-11-01 13:31 UTC). The PR stayed unmerged while it was red.
- **Commit that turned it green:**
  [`bb94186`](https://github.com/DoubleHo05/LeetCpp/pull/1/changes/bb94186a7064fd8306a55b804136801018de5fc5)
  — [run 41312466512](https://github.com/DoubleHo05/LeetCpp/actions/runs/41312466512)
  passed `make check` (`success`, 2026-11-01 13:42 UTC). PR #1 merged at
  14:00 UTC, after the green run.

Both PR #1 commits ran the same `checks` job. Nothing has been pushed straight
to `main` since branch protection was enabled; the only commits on `main`
after the initial commit arrived through PR #1.

## 9. Project Documentation

| Document | Description |
|---|---|
| `AGENTS.md` | Instructions, conventions, and permissions for AI coding agents |
| `AI-LOG.md` | Record of AI-assisted development decisions and incidents |
| `docs/contract/post-labs-labid-submissions.md` | Contract for `POST /labs/{labId}/submissions` |
| `docs/contract/` | API endpoint contracts |
| `docs/` | Architecture and technical documentation |
