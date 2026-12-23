# PA #5 observability setup

This is a configuration plan for the public deployment. It is not evidence that a dashboard, trace viewer or alert is running. Record the deployed `pa5` SHA, dashboard and alert URLs, a real submission ID and screenshots in [PA5.md](../../PA5.md) after setup. Grant graders read-only access; keep database credentials and model keys out of that account.

## Data sources and panels

Connect the public API and worker logs to one searchable log source. Search `submission_id=<id>` across both services and order by time. Expected stages are `api.accepted`, `queue.dequeued`, `sandbox.test_completed`, `tests.completed`, `hard_rule.completed` or `model.completed`/`model.skipped`, `judge.completed`, and `verdicts.persisted`. A failed stage should be visible in the same search. These are correlated logs, not distributed trace spans; a real trace viewer still needs instrumentation and a deployed trace backend.

Use read-only PostgreSQL access for the panels below, scoped to the public database. Do not place submission `code`, prompts, tokens or credentials on the dashboard. Limit the panel time range to the load lab when recording the PA #5 run.

| Panel | Query or source |
| --- | --- |
| HTTP 5xx and 429 | API request logs, grouped by status and minute. The application does not currently store an HTTP request metrics table; configure this panel from the host log source and verify its parser against a real request. |
| Queue depth and oldest age | `SELECT count(*) FILTER (WHERE status = 'pending') AS pending, coalesce(extract(epoch FROM now() - min(created_at) FILTER (WHERE status = 'pending')), 0) AS oldest_pending_seconds FROM jobs;` |
| Submission to result | `SELECT percentile_cont(0.95) WITHIN GROUP (ORDER BY extract(epoch FROM j.completed_at - s.created_at)) AS p95_seconds, count(*) AS completed FROM jobs j JOIN submissions s ON s.id = j.submission_id WHERE j.status = 'completed' AND j.completed_at >= now() - interval '24 hours';` Filter `s.lab_id` to the load lab for its report. This excludes pending and failed jobs; show their counts separately. |
| Judge duration | Parse `duration_ms` from `stage=judge.completed` worker logs, grouped by minute. Verify the parser against one real submission. |
| Model calls and spend by lab | `SELECT s.lab_id, m.model_name, count(*) AS calls, coalesce(sum(m.cost_usd), 0) AS usd FROM model_call_logs m JOIN submissions s ON s.id = m.submission_id WHERE m.skipped_reason IS NULL AND m.provider_request_id NOT IN ('', 'none') AND m.created_at >= now() - interval '24 hours' GROUP BY s.lab_id, m.model_name;` Treat a call as real only when its request ID is present and genuine. |
| Unsure rate | `SELECT s.lab_id, count(*) FILTER (WHERE v.verdict = 'unsure') AS unsure, count(*) AS total FROM verdicts v JOIN submissions s ON s.id = v.submission_id WHERE v.created_at >= now() - interval '24 hours' GROUP BY s.lab_id;` Display `unsure / total`; label this as a constraint verdict rate, not a submission rate. |
| Lab model budget | `SELECT id AS lab_id, model_budget_used_micros / 1000000.0 AS reserved_usd, 0.10 AS cap_usd FROM labs;` The code caps each lab at USD 0.10. Reserved budget and logged actual spend are distinct; display both. |

## SLO and alert

Proposed user-facing SLO: at least 99% of accepted submissions reach a completed job within 15 minutes, measured over a rolling 24 hours. A submission remains in the denominator after 15 minutes even if it is still pending or failed. Calculate it from `submissions.created_at` and `jobs.completed_at`:

```sql
SELECT count(*) FILTER (
         WHERE j.status = 'completed'
           AND j.completed_at <= s.created_at + interval '15 minutes'
       ) AS within_target,
       count(*) AS eligible,
       count(*) FILTER (
         WHERE j.status <> 'completed'
            OR j.completed_at > s.created_at + interval '15 minutes'
       ) AS missed
FROM submissions s
JOIN jobs j ON j.submission_id = s.id
WHERE s.created_at >= now() - interval '24 hours'
  AND s.created_at < now() - interval '15 minutes';
```

Configure an alert on `missed / eligible > 0.01` for two consecutive five-minute evaluations when `eligible >= 20`. Also alert when the oldest pending job exceeds five minutes for two evaluations, or the host's five-minute HTTP 5xx count is nonzero. Route to the on-call channel, record one controlled firing and recovery with timestamps, and link the matching logs. Before claiming the SLO, verify that the public job table has one job per submission and the panel's denominator matches accepted requests during the walkthrough. For the 80-submission load, report the exact completed, pending and failed counts alongside the SLO.

## Evidence to capture

1. Record the public frontend/API URLs, `/version` SHA, dashboard URL and read-only access method.
2. Submit one real request and search its `submission_id` across API and worker logs. Capture the stage sequence and timestamps. Link a real trace only if a trace backend actually shows the API, queue, worker, sandbox, rules/model and persistence path.
3. Capture the dashboard during the 80-submission run, including queue, latency, HTTP errors, model calls, actual USD spend, cap and `unsure` rate.
4. Capture the alert rule, a firing timestamp, its notification/log correlation, and recovery. Record the first bottleneck and any tuning commit in [load/RESULT.md](../../load/RESULT.md).
