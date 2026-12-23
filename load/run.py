"""Submit one solution per student and report the observed PA05 load run."""

import json
import os
import threading
import time
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
from dataclasses import dataclass, field
from datetime import datetime, timezone
from email.utils import parsedate_to_datetime
from http.client import HTTPException
from pathlib import Path
from urllib.error import HTTPError
from urllib.parse import urlsplit
from urllib.request import HTTPRedirectHandler, Request, build_opener
from uuid import UUID, uuid4

STUDENTS = 80
BURST_SECONDS = 10
SEND_SPACING_SECONDS = 0.1  # 80 first attempts span 7.9 seconds.
RUN_SECONDS = 890  # Leave time to print before the marking container is stopped.
REQUEST_SECONDS = 5
POLL_SECONDS = 4
POST_ATTEMPTS = 4


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


HTTP = build_opener(NoRedirect())


@dataclass
class Submission:
    sent_at: float = 0
    submission_id: str | None = None
    student_id: str | None = None
    judged_at: float | None = None
    result: str | None = None
    failure: str | None = None
    responses: Counter = field(default_factory=Counter)


def canonical_uuid(value):
    if not isinstance(value, str):
        return False
    try:
        return str(UUID(value)) == value
    except ValueError:
        return False


def configuration():
    base = os.environ.get("BASE_URL", "").rstrip("/")
    parts = urlsplit(base)
    if (
        parts.scheme not in ("http", "https")
        or not parts.hostname
        or parts.username is not None
        or parts.query
        or parts.fragment
        or any(char.isspace() for char in base)
    ):
        raise ValueError("BASE_URL must be an API base URL without credentials, query or fragment")

    lab = os.environ.get("LOAD_LAB_ID", "")
    if not canonical_uuid(lab):
        raise ValueError("LOAD_LAB_ID must be the canonical UUID of the test lab")

    raw_tokens = os.environ.get("LOAD_STUDENT_TOKENS", "")
    try:
        tokens = json.loads(raw_tokens)
    except ValueError:
        tokens = None
    if (
        not isinstance(tokens, list)
        or len(tokens) != STUDENTS
        or any(not isinstance(token, str) or not token or
               any(not 33 <= ord(char) <= 126 for char in token) for token in tokens)
        or len(set(tokens)) != STUDENTS
    ):
        raise ValueError("LOAD_STUDENT_TOKENS must be a JSON array of 80 distinct bearer tokens")
    return base, lab, tokens


def request(req, deadline):
    remaining = deadline - time.monotonic()
    if remaining <= 0:
        return "deadline", None, None
    try:
        with HTTP.open(req, timeout=min(REQUEST_SECONDS, remaining)) as response:
            try:
                body = json.loads(response.read(65536))
            except (ValueError, UnicodeError):
                body = None
            return response.status, body if isinstance(body, dict) else None, None
    except HTTPError as error:
        with error:
            return error.code, None, error.headers.get("Retry-After")
    except (HTTPException, OSError):
        return "network", None, None


def retry_after(header):
    if header:
        try:
            return max(0, int(header))
        except ValueError:
            try:
                return max(0, parsedate_to_datetime(header).timestamp() - time.time())
            except (ValueError, TypeError, OverflowError, OSError):
                pass
    return 1


def sleep_until_retry(delay, deadline):
    remaining = deadline - time.monotonic()
    if remaining <= delay:
        return False
    time.sleep(delay)
    return True


def exercise(slot, token, base, lab, barrier, deadline, boundary, payload, run_id):
    observation = Submission()
    authorization = {"Authorization": f"Bearer {token}"}
    submission = Request(
        f"{base}/labs/{lab}/submissions",
        data=payload,
        headers={
            **authorization,
            "Content-Type": f"multipart/form-data; boundary={boundary}",
            "Idempotency-Key": f"pa5-{run_id}-{slot}",
        },
    )
    offset = (slot % 20) * 0.1
    barrier.wait(timeout=10)
    time.sleep(slot * SEND_SPACING_SECONDS)
    observation.sent_at = time.monotonic()
    for attempt in range(POST_ATTEMPTS):
        code, body, retry = request(submission, deadline)
        observation.responses[f"POST {code}"] += 1
        if code in (200, 201):
            valid = body and canonical_uuid(body.get("id"))
            student = body.get("studentId") if body else None
            if not valid or body.get("labId") != lab or not isinstance(student, str) or not student:
                observation.failure = "POST invalid response"
                return observation
            observation.submission_id = body["id"]
            observation.student_id = student
            break
        if (
            code not in (429, "network")
            or attempt + 1 == POST_ATTEMPTS
            or not sleep_until_retry(retry_after(retry) + offset, deadline)
        ):
            observation.failure = f"POST {code}"
            return observation

    status_request = Request(
        f"{base}/submissions/{observation.submission_id}",
        headers={**authorization, "Cache-Control": "no-cache"},
    )
    last_status = "poll deadline"
    if not sleep_until_retry(offset, deadline):
        observation.failure = last_status
        return observation
    while time.monotonic() < deadline:
        code, body, retry = request(status_request, deadline)
        observation.responses[f"GET {code}"] += 1
        if code == 200 and body and body.get("id") == observation.submission_id:
            status = body.get("status")
            if status == "judged" and isinstance(body.get("result"), str) and body["result"]:
                observation.judged_at = time.monotonic()
                observation.result = body["result"]
                return observation
            last_status = status if status in ("queued", "judging") else "invalid judge status"
        elif code in (429, 500, 502, 503, 504, "network", "deadline"):
            last_status = f"GET {code}"
        else:
            observation.failure = "GET invalid response" if code == 200 else f"GET {code}"
            return observation
        if not sleep_until_retry(max(POLL_SECONDS, retry_after(retry)), deadline):
            break
    observation.failure = f"unfinished ({last_status})"
    return observation


def percentile(values, percent):
    if not values:
        return None
    rank = (len(values) * percent + 99) // 100
    return round(values[rank - 1], 3)


def summarize(observations, base, lab, run_id, started_at, deadline):
    accepted = [item for item in observations if item.submission_id]
    judged = [
        item for item in accepted
        if item.judged_at is not None and item.judged_at <= deadline
    ]
    failures = Counter(
        item.failure or "deadline" for item in observations
        if item.judged_at is None or item.judged_at > deadline
    )
    responses = Counter()
    ids_by_student = {}
    for item in observations:
        responses.update(item.responses)
        if item.submission_id:
            ids_by_student.setdefault(item.student_id, set()).add(item.submission_id)
    ids = {item.submission_id for item in accepted}
    duplicates = sum(len(student_ids) - 1 for student_ids in ids_by_student.values())
    sent_at = min(item.sent_at for item in observations)
    burst = max(item.sent_at for item in observations) - sent_at
    latencies = sorted(item.judged_at - item.sent_at for item in judged)
    server_errors = sum(count for status, count in responses.items() if status.split()[-1] in SERVER_ERRORS)
    clean = (
        len(judged) == len(ids) == len(ids_by_student) == STUDENTS
        and burst <= BURST_SECONDS
        and server_errors == 0
    )
    report = {
        "run_id": run_id,
        "started_at_utc": started_at,
        "api_base_url": base,
        "lab_id": lab,
        "planned_submissions": STUDENTS,
        "client_first_attempt_window_seconds": round(burst, 3),
        "accepted": len(accepted),
        "distinct_student_ids": len(ids_by_student),
        "unique_submission_ids": sorted(ids),
        "final_judge_results": len(judged),
        "judge_results": dict(Counter(item.result for item in judged)),
        "failed": STUDENTS - len(judged),
        "failures_by_status": dict(failures),
        "http_attempts_by_status": dict(responses),
        "server_error_responses": server_errors,
        "observed_submissions_created_twice": duplicates,
        "repeated_submission_ids_in_responses": len(accepted) - len(ids),
        "submit_to_observed_result_seconds": {
            "p50": percentile(latencies, 50), "p95": percentile(latencies, 95),
        },
        "observed_run_queue_drain_seconds": (
            round(max(item.judged_at for item in judged) - sent_at, 3)
            if len(judged) == STUDENTS else None
        ),
        "model_submissions": None,
        "model_calls": None,
        "model_cost_usd": None,
        "model_metrics_source": "Join these submission IDs with the read-only lab telemetry.",
        "passed_client_observations": clean,
    }
    print(json.dumps(report, indent=2))
    return 0 if clean else 1


SERVER_ERRORS = frozenset(str(code) for code in range(500, 600))


def main():
    try:
        base, lab, tokens = configuration()
    except ValueError as error:
        print(f"Configuration error: {error}")
        return 2

    source = Path(__file__).with_name("submission.cpp").read_bytes()
    run_id = uuid4().hex
    boundary = f"pa5-{run_id}"
    payload = (
        f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="submission.cpp"\r\n'
        "Content-Type: text/plain\r\n\r\n"
    ).encode() + source + f"\r\n--{boundary}--\r\n".encode()
    barrier = threading.Barrier(STUDENTS + 1)
    started_at = datetime.now(timezone.utc).isoformat(timespec="seconds")
    deadline = time.monotonic() + RUN_SECONDS
    with ThreadPoolExecutor(max_workers=STUDENTS) as pool:
        futures = [
            pool.submit(exercise, slot, token, base, lab, barrier, deadline, boundary, payload, run_id)
            for slot, token in enumerate(tokens)
        ]
        barrier.wait(timeout=10)
        observations = [future.result() for future in futures]
    return summarize(observations, base, lab, run_id, started_at, deadline)


if __name__ == "__main__":
    raise SystemExit(main())
