"""Exercise the PA#3 API with a separate model-off worker and a local test database."""

import argparse
from datetime import datetime, timedelta, timezone
import json
import os
from pathlib import Path
import socket
import subprocess
import tempfile
import time
from urllib.error import HTTPError, URLError
from urllib.request import Request, urlopen
from uuid import uuid4

ROOT = Path(__file__).resolve().parents[1]
DATA = ROOT / "eval" / "dev-set"


def request(base, path, token, status, *, data=None, headers=None):
    request_headers = {"Authorization": f"Bearer {token}", **(headers or {})}
    if isinstance(data, dict):
        request_headers["Content-Type"] = "application/json"
        data = json.dumps(data).encode()
    req = Request(base + path, data=data, headers=request_headers)
    try:
        response = urlopen(req, timeout=4)
    except HTTPError as error:
        response = error
    with response:
        body = response.read()
        assert response.code == status, (path, status, response.code, body)
        return json.loads(body)


def wait_for(check, timeout):
    deadline = time.monotonic() + timeout
    while not check():
        if time.monotonic() >= deadline:
            raise AssertionError("timed out waiting for the PA#3 flow")
        time.sleep(0.1)


def submit(base, lab, path, token, key, status):
    boundary = uuid4().hex
    payload = (
        f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="{path.name}"\r\n\r\n'.encode()
        + path.read_bytes()
        + f"\r\n--{boundary}--\r\n".encode()
    )
    return request(
        base, f"/labs/{lab}/submissions", token, status, data=payload,
        headers={"Content-Type": f"multipart/form-data; boundary={boundary}", "Idempotency-Key": key},
    )


def lab_payload(data, problem_id, title):
    problem = data / "problems" / problem_id
    cases = [
        {"input": file.read_text(), "expectedOutput": file.with_suffix(".out").read_text()}
        for file in sorted((problem / "tests").glob("*.in"))
    ]
    return {
        "classId": "class-a", "title": title, "statement": (problem / "statement.md").read_text(),
        "opensAt": "2000-01-01T00:00:00Z", "closesAt": "2100-01-01T00:00:00Z",
        "constraints": json.loads((problem / "constraints.json").read_text()), "tests": cases,
    }


def exercise(base, worker, env):
    sort_merge = lab_payload(DATA, "sort-merge", "Sort with merge sort")
    closes_at = datetime.now(timezone.utc) + timedelta(seconds=20)
    sort_merge["closesAt"] = closes_at.isoformat().replace("+00:00", "Z")
    lab = request(base, "/labs", "ta-class-a", 201, data=sort_merge)["id"]
    public_lab = request(base, f"/labs/{lab}", "student-1", 200)
    assert public_lab["constraints"] and "tests" not in public_lab
    request(base, f"/labs/{lab}", "ta-class-b", 404)
    submitted = {}
    for name in ("s01", "s09", "s04"):
        source = DATA / "solutions" / "sort-merge" / f"{name}.cpp"
        first = submit(base, lab, source, "student-1", name, 201)
        assert submit(base, lab, source, "student-1", name, 200) == first
        submitted[name] = first["id"]
        assert request(base, f"/submissions/{first['id']}", "student-1", 200)["status"] == "queued"

    queue = f"/labs/{lab}/review-queue"
    publish = f"/labs/{lab}/publish"
    request(base, queue, "ta-class-b", 404)
    request(base, queue, "student-1", 403)
    assert request(base, publish, "ta-class-a", 409, data=b"")["type"].endswith("submission-window-open")

    def all_judged():
        return all(request(base, f"/submissions/{sid}", "student-1", 200)["status"] == "judged"
                   for sid in submitted.values())

    with subprocess.Popen([worker], env=env) as proc:
        try:
            wait_for(all_judged, 90)
        finally:
            proc.terminate()
            proc.wait(timeout=10)

    for sid in submitted.values():
        student_view = request(base, f"/submissions/{sid}", "student-1", 200)
        assert student_view["result"] == "accepted", student_view
        assert student_view["testResults"] == ["accepted"] * len(sort_merge["tests"]), student_view
        assert not {"verdict", "evidence", "deduction"}.intersection(student_view), student_view
        request(base, f"/submissions/{sid}", "student-2", 404)

    verdicts = request(base, queue, "ta-class-a", 200)["items"]
    assert len(verdicts) == 2, verdicts
    assert {v["submissionId"] for v in verdicts} == {submitted["s04"]}, verdicts
    assert {v["constraintId"] for v in verdicts} == {"C1", "C2"}, verdicts
    by_pair = {(v["submissionId"], v["constraintId"]): v for v in verdicts}
    violated = by_pair[submitted["s04"], "C1"]
    assert violated["verdict"] == "violation" and violated["defaultDeduction"] == 3
    assert any(e["line"] == 11 and "sort(" in e["text"] for e in violated["evidence"])
    assert by_pair[submitted["s04"], "C2"]["verdict"] == "unsure"

    team = ROOT / "eval" / "team-cases"
    team_lab = request(base, "/labs", "ta-class-a", 201,
                       data=lab_payload(team, "team-cases", "Custom binary search"))["id"]
    team_submissions = [
        submit(base, team_lab, source, "student-2", source.stem, 201)["id"]
        for source in sorted((team / "solutions" / "team-cases").glob("*.cpp"))
    ]
    assert len(team_submissions) == 10

    def team_accepted():
        states = [request(base, f"/submissions/{sid}", "student-2", 200) for sid in team_submissions]
        if not all(sub["status"] == "judged" for sub in states):
            return False
        assert all(sub["result"] == "accepted" for sub in states), states
        return True

    with subprocess.Popen([worker], env=env) as proc:
        try:
            wait_for(team_accepted, 90)
            assert request(base, queue, "ta-class-a", 200)["items"] == verdicts
        finally:
            proc.terminate()
            proc.wait(timeout=10)

    wait_for(lambda: datetime.now(timezone.utc) >= closes_at, 30)
    request(base, publish, "ta-class-a", 409, data=b"")
    request(base, f"/verdicts/{violated['verdictId']}/review", "ta-class-b", 404, data={"verdict": "violation"})
    for verdict in verdicts:
        request(base, f"/verdicts/{verdict['verdictId']}/review", "ta-class-a", 200,
                data={"verdict": "violation" if verdict == violated else "pass"})
    marked = f"/submissions/{submitted['s04']}"
    assert "deductionApplied" not in request(base, marked, "student-1", 200)
    request(base, publish, "student-1", 403, data=b"")
    request(base, publish, "ta-class-b", 404, data=b"")
    request(base, publish, "ta-class-a", 200, data=b"")
    assert request(base, marked, "student-1", 200)["deductionApplied"] == 3
    assert "deductionApplied" not in request(base, f"/submissions/{submitted['s01']}", "student-1", 200)
    assert "deductionApplied" not in request(base, f"/submissions/{submitted['s09']}", "student-1", 200)
    request(base, marked, "student-2", 404)
    print("API/worker flow passed, including the counted submission and ten team solutions")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--lab-json", action="store_true", help="print the sort-merge lab JSON for the TA")
    if parser.parse_args().lab_json:
        print(json.dumps(lab_payload(DATA, "sort-merge", "Sort with merge sort"), indent=2))
        return
    database = os.environ["PA3_TEST_DATABASE_URL"]
    with tempfile.TemporaryDirectory(prefix="leetkob-flow-") as tmp, socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]
        commands = [str(Path(tmp) / name) for name in ("api", "worker")]
        for target in commands:
            subprocess.run(["go", "build", "-o", target, f"./cmd/{Path(target).name}"],
                           cwd=ROOT / "backend", check=True)
        env = dict(os.environ, DATABASE_URL=database, API_ADDR=f"127.0.0.1:{port}", MODEL_OFF="1")
        base = f"http://127.0.0.1:{port}"
        sock.close()
        with subprocess.Popen([commands[0]], env=env) as proc:
            try:
                def api_ready():
                    try:
                        request(base, "/submissions/probe", "student-1", 404)
                    except URLError:
                        return False
                    return True
                wait_for(api_ready, 7)
                exercise(base, commands[1], env)
            finally:
                proc.terminate()
                proc.wait(timeout=10)


if __name__ == "__main__":
    main()
