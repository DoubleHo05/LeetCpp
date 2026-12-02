"use client";

import { useState } from "react";
import type { FormEvent } from "react";

const accounts = [
  ["ta-class-a", "TA Alice · Class A"],
  ["ta-class-b", "TA Bob · Class B"],
  ["student-1", "Student 1 · Class A"],
  ["student-2", "Student 2 · Class A"],
  ["admin-token", "Admin"],
];

type Constraint = { id: string; text: string; deduction: number };
type Lab = {
  id: string;
  title: string;
  statement: string;
  constraints: Constraint[];
};
type Submission = {
  id: string;
  status: string;
  result?: string;
  testResults?: string[];
  deductionApplied?: number;
};
type ReviewItem = {
  verdictId: string;
  submissionId: string;
  constraintId: string;
  constraintText: string;
  verdict: string;
  reason?: string;
  evidence: { line: number; text: string }[];
  defaultDeduction: number;
  appliedDeduction: number;
  reviewed: boolean;
};

export default function Home() {
  const [account, setAccount] = useState("");
  const [labId, setLabId] = useState("");
  const [lab, setLab] = useState<Lab>();
  const [submission, setSubmission] = useState<Submission>();
  const [items, setItems] = useState<ReviewItem[]>();
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const isStudent = account.startsWith("student-");

  async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
    const headers = new Headers(init.headers);
    headers.set("Authorization", `Bearer ${account}`);
    const response = await fetch(`/judge-api${path}`, { ...init, headers });
    const body = await response.json();
    if (!response.ok)
      throw new Error(body.detail || `Request failed (${response.status})`);
    return body;
  }

  function run(task: () => Promise<void>) {
    setBusy(true);
    setNotice("");
    void task()
      .catch((error: unknown) =>
        setNotice(error instanceof Error ? error.message : "Request failed"),
      )
      .finally(() => setBusy(false));
  }

  const labPath = `/labs/${encodeURIComponent(labId.trim())}`;

  function switchAccount(value: string) {
    setAccount(value);
    setLab(undefined);
    setSubmission(undefined);
    setItems(undefined);
    setNotice("");
  }

  function createLab(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const file = new FormData(event.currentTarget).get("lab");
    if (!(file instanceof File) || !file.size) return;
    run(async () => {
      const created = await api<{ id: string }>("/labs", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: await file.text(),
      });
      setLabId(created.id);
      setLab(await api<Lab>(`/labs/${created.id}`));
      setItems(undefined);
      setNotice("Lab created. Share its ID with students.");
    });
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    run(async () => {
      const queued = await api<Submission>(`${labPath}/submissions`, {
        method: "POST",
        headers: { "Idempotency-Key": crypto.randomUUID() },
        body: data,
      });
      setSubmission(queued);
    });
  }

  async function loadQueue() {
    const queue = await api<{ items: ReviewItem[] }>(`${labPath}/review-queue`);
    setItems(queue.items);
  }

  return (
    <main>
      <header>
        <h1>LeeTKOB</h1>
        <label htmlFor="account">Demo account</label>
        <select
          id="account"
          value={account}
          disabled={busy}
          onChange={(e) => switchAccount(e.target.value)}
        >
          <option value="">Select an account</option>
          {accounts.map(([token, label]) => (
            <option key={token} value={token}>
              {label}
            </option>
          ))}
        </select>
      </header>

      {notice && <p role="status">{notice}</p>}

      {account && (
        <>
          {!isStudent && (
            <section aria-labelledby="create-heading">
              <h2 id="create-heading">Create a lab</h2>
              <form onSubmit={createLab}>
                <label htmlFor="lab-file">Lab JSON</label>
                <input
                  id="lab-file"
                  name="lab"
                  type="file"
                  accept=".json"
                  required
                />
                <button disabled={busy}>Create lab</button>
              </form>
            </section>
          )}

          <section aria-labelledby="open-heading">
            <h2 id="open-heading">Open a lab</h2>
            <form
              onSubmit={(event) => {
                event.preventDefault();
                setLab(undefined);
                setSubmission(undefined);
                setItems(undefined);
                run(async () => setLab(await api<Lab>(labPath)));
              }}
            >
              <label htmlFor="lab-id">Lab ID</label>
              <input
                id="lab-id"
                value={labId}
                onChange={(event) => {
                  setLabId(event.target.value);
                  setLab(undefined);
                  setSubmission(undefined);
                  setItems(undefined);
                }}
                required
              />
              <button disabled={busy}>Open lab</button>
            </form>
          </section>

          {lab && (
            <section>
              <h2>{lab.title || "Lab assignment"}</h2>
              <pre>{lab.statement}</pre>
              <h3>Constraints</h3>
              <ul>
                {lab.constraints.map((rule) => (
                  <li key={rule.id}>
                    {rule.text} · {rule.deduction} points
                  </li>
                ))}
              </ul>
              {isStudent ? (
                <>
                  <p>
                    Hard rules and a model review your code. The model receives
                    the statement, constraints, and code with comments and
                    student identity removed. A TA reviews proposed deductions.
                  </p>
                  <form onSubmit={submit}>
                    <label htmlFor="source-file">C++ source</label>
                    <input
                      id="source-file"
                      name="file"
                      type="file"
                      accept=".cpp,.cc,.cxx,.h,.hpp"
                      required
                    />
                    <button disabled={busy}>Submit</button>
                  </form>
                  {submission && (
                    <div aria-live="polite">
                      <p>Submission {submission.id}</p>
                      <p>
                        {submission.status}
                        {submission.result && ` · ${submission.result}`}
                      </p>
                      {submission.testResults && (
                        <ol>
                          {submission.testResults.map((result, i) => (
                            <li key={i}>{result}</li>
                          ))}
                        </ol>
                      )}
                      {submission.deductionApplied !== undefined && (
                        <p>
                          Published deduction: {submission.deductionApplied}{" "}
                          points
                        </p>
                      )}
                      <button
                        disabled={busy}
                        onClick={() =>
                          run(async () =>
                            setSubmission(
                              await api<Submission>(
                                `/submissions/${submission.id}`,
                              ),
                            ),
                          )
                        }
                      >
                        Refresh submission
                      </button>
                    </div>
                  )}
                </>
              ) : (
                <div className="actions">
                  <button disabled={busy} onClick={() => run(loadQueue)}>
                    Load review queue
                  </button>
                  <button
                    disabled={busy}
                    onClick={() =>
                      run(async () => {
                        await api(`${labPath}/publish`, { method: "POST" });
                        setNotice("Lab published.");
                      })
                    }
                  >
                    Publish lab
                  </button>
                </div>
              )}
            </section>
          )}

          {items && (
            <section>
              <h2>TA review queue</h2>
              {!items.length && <p>No constraint verdicts yet.</p>}
              {items.map((item) => (
                <article key={item.verdictId}>
                  <h3>
                    {item.constraintId} · {item.verdict}
                  </h3>
                  <p>{item.constraintText}</p>
                  {item.reason === "lab_cost_cap" && (
                    <p>
                      The remaining lab budget could not cover a model call.
                    </p>
                  )}
                  <p>
                    Submission {item.submissionId} · Default deduction{" "}
                    {item.defaultDeduction}
                  </p>
                  {item.evidence.map((evidence) => (
                    <pre key={evidence.line}>
                      {evidence.line}: {evidence.text}
                    </pre>
                  ))}
                  <form
                    onSubmit={(event) => {
                      event.preventDefault();
                      const data = new FormData(event.currentTarget);
                      run(async () => {
                        await api(`/verdicts/${item.verdictId}/review`, {
                          method: "POST",
                          headers: { "Content-Type": "application/json" },
                          body: JSON.stringify({
                            deduction: Number(data.get("deduction")),
                          }),
                        });
                        await loadQueue();
                      });
                    }}
                  >
                    <label htmlFor={item.verdictId}>TA deduction</label>
                    <input
                      id={item.verdictId}
                      name="deduction"
                      type="number"
                      min="0"
                      max="10"
                      step="0.01"
                      defaultValue={
                        item.reviewed
                          ? item.appliedDeduction
                          : item.verdict === "violation"
                            ? item.defaultDeduction
                            : 0
                      }
                      required
                    />
                    <button disabled={busy}>
                      {item.reviewed ? "Update review" : "Confirm review"}
                    </button>
                  </form>
                </article>
              ))}
            </section>
          )}
        </>
      )}
    </main>
  );
}
