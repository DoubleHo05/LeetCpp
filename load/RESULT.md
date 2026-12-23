# PA05 public load-test result

**Status: Pending public run.** Replace the blanks with measurements from the real run. Use `Unavailable` with a reason for any metric the team could not verify.

## Run details

| Field | Actual run |
| --- | --- |
| Start and end date/time with time zone | |
| Public API base URL | |
| Version endpoint and deployed commit SHA | |
| Runner commit SHA, if different | |
| Lab UUID and runner run ID | |
| Setup | Confirm 80 distinct student accounts in one open lab, the judge sandbox enabled, and the model spending cap configured. |
| Docker command and exit code | See [build and run commands](../PA5.md#load-test). Record the actual command and exit code without credentials. |

## Runner output

Paste the full JSON from the real run. Preserve the HTTP status counts, submission IDs and timing fields.

```json
```

## Results and server-side checks

| Metric | Actual result | Evidence or notes |
| --- | --- | --- |
| Distinct student accounts and first-attempt count | | Expected 80 accounts, one logical submission each. |
| First-attempt send window and server arrival window | | Report both in seconds. The send target is 10 seconds. |
| Submissions accepted | | Compare the runner count with stored submissions for the run. |
| Final judge results within 15 minutes | | Report final count and result breakdown. |
| Failed, refused or unfinished submissions | | Report counts by status, including any requests that never entered the queue. |
| Duplicate submissions created | | Check server records for the run. Count retries that replayed the original submission separately. |
| HTTP 5xx responses and retried 429 responses | | Use the runner's HTTP counters. |
| Submission-to-result p50 and p95 | | Report seconds. Specify whether measured by client polling or server timestamps. |
| Queue drain time | | Report seconds and confirm the queue state against the dashboard. If it did not drain, record the remaining depth. |

## Model usage and spend

Match the runner's submission IDs to the run's model telemetry. Report measured values even if the runner JSON has nulls for these fields.

| Metric | Actual result | Evidence |
| --- | --- | --- |
| Distinct submissions that reached the model | | |
| Provider model call count | | |
| Measured model cost in USD and lab spending cap | | |
| Cap reached and `unsure` fallback | | Record whether the cap fired and the effect on verdicts. |

## Dashboard evidence

Attach or embed a screenshot **captured during the run**. Record the capture time and time zone, and link the read-only dashboard view for the same time window. Include the panels that support the bottleneck finding.

- Screenshot:
- Capture time:
- Dashboard link and time range:

## First bottleneck and change

- **What saturated first** — identify the limiting resource and when it saturated. Cite the metric, trace or log that shows it.
- **What the team changed** — describe the change and link the commit or PR.
- **Verification** — record the rerun result or link supporting evidence. If a rerun is pending, say so.
