"use client";

import { useEffect, useState } from "react";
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
type LabSummary = {
  id: string;
  classId: string;
  title: string;
  opensAt: string;
  closesAt: string;
  published: boolean;
};
type SubmissionSummary = {
  id: string;
  filename: string;
  status: string;
  result?: string;
  createdAt: string;
};
type Submission = {
  id: string;
  filename?: string;
  createdAt?: string;
  status: string;
  code?: string;
  result?: string;
  testResults?: string[];
  deductionApplied?: number;
  score?: number;
  deductions?: {
    verdictId: string;
    constraintId: string;
    constraintText: string;
    amount: number;
    evidence: { line: number; text: string }[];
    reason: string;
  }[];
  appeals?: Appeal[];
};
type Appeal = {
  id: string;
  verdictId: string;
  submissionId: string;
  explanation: string;
  status: "pending" | "accepted" | "rejected";
  decisionReason?: string;
  decidedBy?: string;
  decidedAt?: string;
  priorDeduction: number;
  newDeduction: number;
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
  const [labs, setLabs] = useState<LabSummary[]>();
  const [submission, setSubmission] = useState<Submission>();
  const [submissions, setSubmissions] = useState<SubmissionSummary[]>();
  const [items, setItems] = useState<ReviewItem[]>();
  const [reviewCode, setReviewCode] = useState<Record<string, string>>({});
  const [appeals, setAppeals] = useState<Appeal[]>();
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const isStudent = account.startsWith("student-");

  useEffect(() => {
    if (!isStudent || !submission?.id) return;
    const id = submission.id;
    const token = account;
    let active = true;
    let polling = false;
    const refresh = async () => {
      if (polling || document.visibilityState === "hidden") return;
      polling = true;
      try {
        const response = await fetch(
          `/judge-api/submissions/${encodeURIComponent(id)}`,
          {
            headers: { Authorization: `Bearer ${token}` },
            cache: "no-store",
          },
        );
        if (response.ok) {
          const next = (await response.json()) as Submission;
          if (active)
            setSubmission((current) => (current?.id === id ? next : current));
        }
      } catch {
        // A transient polling error should not erase the last visible result.
      } finally {
        polling = false;
      }
    };
    void refresh();
    const timer = window.setInterval(() => void refresh(), 2000);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, [account, isStudent, submission?.id]);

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
    setLabId("");
    setLab(undefined);
    setLabs(undefined);
    setSubmission(undefined);
    setSubmissions(undefined);
    setItems(undefined);
    setReviewCode({});
    setAppeals(undefined);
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
      setLabs(undefined);
      setItems(undefined);
      setReviewCode({});
      setAppeals(undefined);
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
      setSubmissions((current) => [
        {
          id: queued.id,
          filename: queued.filename || (data.get("file") as File).name,
          status: queued.status,
          createdAt: queued.createdAt || new Date().toISOString(),
        },
        ...(current || []).filter((item) => item.id !== queued.id),
      ]);
    });
  }

  async function loadLabs() {
    setLabs((await api<{ items: LabSummary[] }>("/labs")).items);
  }

  async function loadSubmissions() {
    setSubmissions(
      (await api<{ items: SubmissionSummary[] }>(`${labPath}/submissions`))
        .items,
    );
  }

  async function openLab(id: string) {
    setLabId(id);
    setLab(undefined);
    setSubmission(undefined);
    setSubmissions(undefined);
    setItems(undefined);
    setReviewCode({});
    setAppeals(undefined);
    setLab(await api<Lab>(`/labs/${encodeURIComponent(id)}`));
  }

  async function loadQueue() {
    const queue = await api<{ items: ReviewItem[] }>(`${labPath}/review-queue`);
    setItems(queue.items);
  }

  async function loadAppeals() {
    const response = await api<{ items: Appeal[] }>(`${labPath}/appeals`);
    setAppeals(response.items);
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

          <section aria-labelledby="browse-heading">
            <h2 id="browse-heading">
              {isStudent ? "Available labs" : "Your labs"}
            </h2>
            <button disabled={busy} onClick={() => run(loadLabs)}>
              {labs ? "Refresh labs" : "Show labs"}
            </button>
            {labs && !labs.length && <p>No labs available yet.</p>}
            {labs && !!labs.length && (
              <ul>
                {labs.map((item) => (
                  <li key={item.id}>
                    <button
                      disabled={busy}
                      onClick={() => run(() => openLab(item.id))}
                    >
                      Open {item.title || "Untitled lab"}
                    </button>{" "}
                    {item.published ? "Published" : "Unpublished"} · closes{" "}
                    {new Date(item.closesAt).toLocaleString()}
                  </li>
                ))}
              </ul>
            )}
          </section>

          <section aria-labelledby="open-heading">
            <h2 id="open-heading">Open a lab</h2>
            <form
              onSubmit={(event) => {
                event.preventDefault();
                run(() => openLab(labId.trim()));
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
                  setSubmissions(undefined);
                  setItems(undefined);
                  setReviewCode({});
                  setAppeals(undefined);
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
                  <form
                    onSubmit={(event) => {
                      event.preventDefault();
                      const data = new FormData(event.currentTarget);
                      const id = String(data.get("submissionId") || "").trim();
                      if (!id) return;
                      run(async () =>
                        setSubmission(
                          await api<Submission>(
                            `/submissions/${encodeURIComponent(id)}`,
                          ),
                        ),
                      );
                    }}
                  >
                    <label htmlFor="submission-id">
                      Open a previous submission by ID
                    </label>
                    <input id="submission-id" name="submissionId" required />
                    <button disabled={busy}>Open submission</button>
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
                        <>
                          <p>
                            Published deduction: {submission.deductionApplied}{" "}
                            points
                          </p>
                          {submission.score !== undefined && (
                            <p>Published mark: {submission.score}/10</p>
                          )}
                          {submission.deductions?.map((item) => (
                            <article key={item.verdictId}>
                              <h3>
                                {item.constraintText || item.constraintId}
                              </h3>
                              <p>Deduction: {item.amount} points</p>
                              <p>Reason: {item.reason}</p>
                              {item.evidence.map((line) => (
                                <pre key={line.line}>
                                  {line.line}: {line.text}
                                </pre>
                              ))}
                              {submission.appeals?.some(
                                (appeal) => appeal.verdictId === item.verdictId,
                              ) ? (
                                <p>
                                  Appeal already submitted for this deduction.
                                </p>
                              ) : (
                                <form
                                  onSubmit={(event) => {
                                    event.preventDefault();
                                    const data = new FormData(
                                      event.currentTarget,
                                    );
                                    run(async () => {
                                      await api(
                                        `/verdicts/${item.verdictId}/appeals`,
                                        {
                                          method: "POST",
                                          headers: {
                                            "Content-Type": "application/json",
                                          },
                                          body: JSON.stringify({
                                            explanation: String(
                                              data.get("explanation") || "",
                                            ),
                                          }),
                                        },
                                      );
                                      setSubmission(
                                        await api<Submission>(
                                          `/submissions/${submission.id}`,
                                        ),
                                      );
                                    });
                                  }}
                                >
                                  <label htmlFor={`${item.verdictId}-appeal`}>
                                    Appeal explanation
                                  </label>
                                  <textarea
                                    id={`${item.verdictId}-appeal`}
                                    name="explanation"
                                    maxLength={2000}
                                    required
                                  />
                                  <button disabled={busy}>
                                    Appeal this deduction
                                  </button>
                                </form>
                              )}
                            </article>
                          ))}
                          {submission.appeals?.map((appeal) => (
                            <article key={appeal.id}>
                              <h3>Appeal for {appeal.verdictId}</h3>
                              <p>Status: {appeal.status}</p>
                              <p>Your explanation: {appeal.explanation}</p>
                              {appeal.decisionReason && (
                                <p>TA reason: {appeal.decisionReason}</p>
                              )}
                              {appeal.decidedBy && (
                                <p>
                                  Decided by {appeal.decidedBy} at{" "}
                                  {appeal.decidedAt}
                                </p>
                              )}
                            </article>
                          ))}
                        </>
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
                  <h3>My submissions</h3>
                  <button disabled={busy} onClick={() => run(loadSubmissions)}>
                    {submissions
                      ? "Refresh my submissions"
                      : "Show my submissions"}
                  </button>
                  {submissions && !submissions.length && (
                    <p>No submissions yet.</p>
                  )}
                  {submissions && !!submissions.length && (
                    <ul>
                      {submissions.map((item) => (
                        <li key={item.id}>
                          <button
                            disabled={busy}
                            onClick={() =>
                              run(async () =>
                                setSubmission(
                                  await api<Submission>(
                                    `/submissions/${encodeURIComponent(item.id)}`,
                                  ),
                                ),
                              )
                            }
                          >
                            Open {item.filename}
                          </button>{" "}
                          {item.status}
                          {item.result && ` · ${item.result}`} ·{" "}
                          {new Date(item.createdAt).toLocaleString()}
                        </li>
                      ))}
                    </ul>
                  )}
                </>
              ) : (
                <div className="actions">
                  <button disabled={busy} onClick={() => run(loadQueue)}>
                    Load review queue
                  </button>
                  <button disabled={busy} onClick={() => run(loadAppeals)}>
                    Load appeals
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
                  <button
                    disabled={busy}
                    onClick={() =>
                      run(async () => {
                        const detail = await api<Submission>(
                          `/submissions/${item.submissionId}`,
                        );
                        setReviewCode((current) => ({
                          ...current,
                          [item.submissionId]: detail.code || "",
                        }));
                      })
                    }
                  >
                    View code for {item.submissionId}
                  </button>
                  {reviewCode[item.submissionId] !== undefined && (
                    <pre aria-label={`Code for ${item.submissionId}`}>
                      {reviewCode[item.submissionId]
                        .split("\n")
                        .map((line, index) => `${index + 1}: ${line}`)
                        .join("\n")}
                    </pre>
                  )}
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
                            verdict: String(data.get("verdict")),
                            evidence:
                              data.get("evidenceLine") &&
                              data.get("evidenceText")
                                ? [
                                    {
                                      line: Number(data.get("evidenceLine")),
                                      text: String(data.get("evidenceText")),
                                    },
                                  ]
                                : [],
                            reason: String(data.get("reason") || ""),
                          }),
                        });
                        await loadQueue();
                      });
                    }}
                  >
                    <label htmlFor={item.verdictId}>TA decision</label>
                    <select
                      id={item.verdictId}
                      name="verdict"
                      defaultValue={
                        item.verdict === "unsure" ? "" : item.verdict
                      }
                      required
                    >
                      <option value="" disabled>
                        Choose a decision
                      </option>
                      <option value="pass">Pass</option>
                      <option value="violation">
                        Violation (deduct {item.defaultDeduction})
                      </option>
                    </select>
                    <label htmlFor={`${item.verdictId}-evidence-line`}>
                      Evidence line (required when changing to violation)
                    </label>
                    <input
                      id={`${item.verdictId}-evidence-line`}
                      name="evidenceLine"
                      type="number"
                      min="1"
                    />
                    <label htmlFor={`${item.verdictId}-evidence-text`}>
                      Code at that line
                    </label>
                    <input
                      id={`${item.verdictId}-evidence-text`}
                      name="evidenceText"
                    />
                    <label htmlFor={`${item.verdictId}-reason`}>
                      Reason for student
                    </label>
                    <input
                      id={`${item.verdictId}-reason`}
                      name="reason"
                      type="text"
                      maxLength={2000}
                      defaultValue={item.reason || ""}
                    />
                    <button disabled={busy}>
                      {item.reviewed ? "Update review" : "Confirm review"}
                    </button>
                  </form>
                </article>
              ))}
            </section>
          )}

          {appeals && (
            <section>
              <h2>Pending appeals</h2>
              {!appeals.length && <p>No pending appeals.</p>}
              {appeals.map((appeal) => (
                <article key={appeal.id}>
                  <h3>Submission {appeal.submissionId}</h3>
                  <p>
                    Verdict {appeal.verdictId} · {appeal.priorDeduction} points
                  </p>
                  <p>Student explanation: {appeal.explanation}</p>
                  <form
                    onSubmit={(event) => {
                      event.preventDefault();
                      const data = new FormData(event.currentTarget);
                      run(async () => {
                        await api(`/appeals/${appeal.id}/decision`, {
                          method: "POST",
                          headers: { "Content-Type": "application/json" },
                          body: JSON.stringify({
                            decision: data.get("decision"),
                            reason: data.get("reason"),
                          }),
                        });
                        await loadAppeals();
                      });
                    }}
                  >
                    <label htmlFor={`${appeal.id}-decision`}>Decision</label>
                    <select
                      id={`${appeal.id}-decision`}
                      name="decision"
                      required
                    >
                      <option value="rejected">Reject</option>
                      <option value="accepted">Accept</option>
                    </select>
                    <label htmlFor={`${appeal.id}-reason`}>
                      Decision reason
                    </label>
                    <textarea
                      id={`${appeal.id}-reason`}
                      name="reason"
                      maxLength={2000}
                      required
                    />
                    <button disabled={busy}>Decide appeal</button>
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
