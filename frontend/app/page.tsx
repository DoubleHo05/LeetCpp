"use client";

import { useCallback, useEffect, useState, type FormEvent } from "react";
import { LabForm } from "./lab-form";

type Role = "student" | "ta" | "admin";
const roles: { id: Role; label: string; description: string }[] = [
  {
    id: "student",
    label: "Student",
    description: "Submit C++ and view results",
  },
  {
    id: "ta",
    label: "Teaching assistant",
    description: "Create labs and review submissions",
  },
  {
    id: "admin",
    label: "Administrator",
    description: "View labs across classes",
  },
];
const accounts: Record<Role, { id: string; label: string }[]> = {
  student: [
    { id: "student-1", label: "Student 1 · Class A" },
    { id: "student-2", label: "Student 2 · Class A" },
  ],
  ta: [
    { id: "ta-class-a", label: "TA Alice · Class A" },
    { id: "ta-class-b", label: "TA Bob · Class B" },
  ],
  admin: [{ id: "admin-token", label: "Admin" }],
};
type Lab = {
  id: string;
  classId: string;
  title: string;
  opensAt: string;
  closesAt: string;
  published: boolean;
  publishedAt?: string;
};
type Detail = Lab & {
  statement: string;
  constraints: { id: string; text: string; deduction: number }[];
};
type Workspace = {
  userId: string;
  role: Role;
  classIds: string[];
  labs: Lab[];
};
type Evidence = { line: number; text: string }[];
type Deduction = {
  verdictId: string;
  constraintText: string;
  amount: number;
  reason: string;
  evidence: Evidence;
};
type Submission = {
  id: string;
  filename: string;
  status: string;
  createdAt: string;
  result?: string;
  testResults?: string[];
  deductionApplied?: number;
  score?: number;
  appeals?: Appeal[];
  deductions?: Deduction[];
};
type Review = {
  verdictId: string;
  submissionId: string;
  studentId: string;
  constraintId: string;
  constraintText: string;
  verdict: string;
  reason?: string;
  evidence: Evidence;
  defaultDeduction: number;
  appliedDeduction: number;
  reviewed: boolean;
};
type Appeal = {
  id: string;
  verdictId: string;
  submissionId: string;
  studentId: string;
  priorDeduction: number;
  newDeduction: number;
  explanation: string;
  status: string;
  createdAt: string;
  decidedBy?: string;
  decidedAt?: string;
  decisionReason?: string;
};
type Api = <T>(path: string, init?: RequestInit) => Promise<T>;

async function request<T>(
  account: string,
  path: string,
  init?: RequestInit,
): Promise<T> {
  const headers = new Headers(init?.headers);
  headers.set("Authorization", `Bearer ${account}`);
  const response = await fetch(`/judge-api${path}`, {
    ...init,
    headers,
    cache: "no-store",
  });
  const body = await response.json().catch(() => null);
  if (!response.ok)
    throw new Error(body?.detail || `Request failed (${response.status})`);
  return body;
}
function post(body: object): RequestInit {
  return {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  };
}
function message(error: unknown) {
  return error instanceof Error ? error.message : "Request failed";
}
const date = (value: string) =>
  new Date(value).toLocaleString([], {
    dateStyle: "medium",
    timeStyle: "short",
  });
function phase(lab: Lab) {
  if (lab.published) return "Published";
  if (Date.now() < Date.parse(lab.opensAt)) return "Scheduled";
  return Date.now() > Date.parse(lab.closesAt) ? "Closed" : "Open";
}
function EvidenceBlock({ evidence }: { evidence: Evidence }) {
  return (
    evidence.length > 0 && (
      <pre className="evidence">
        {evidence.map(({ line, text }) => `${line}: ${text}`).join("\n")}
      </pre>
    )
  );
}

export default function Home() {
  const [role, setRole] = useState<Role>("student");
  const [account, setAccount] = useState(accounts.student[0].id);
  const [session, setSession] = useState<Workspace>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function enter(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      setSession(await request<Workspace>(account, "/workspace"));
    } catch (err) {
      setError(message(err));
    } finally {
      setBusy(false);
    }
  }
  if (session)
    return (
      <Dashboard
        account={account}
        session={session}
        signOut={() => setSession(undefined)}
      />
    );
  return (
    <main className="entry">
      <div className="entry-aside">
        <div className="brand">
          <span aria-hidden="true">&lt;/&gt;</span> LeeTKOB
        </div>
        <div className="entry-intro">
          <p className="muted">C++ lab workspace</p>
          <h1>
            From submission
            <br />
            to feedback.
          </h1>
        </div>
        <div className="pipeline" aria-hidden="true">
          <span>Submit</span>
          <span>Judge</span>
          <span>Review</span>
        </div>
      </div>
      <div className="entry-main">
        <form onSubmit={enter} className="entry-form">
          <h2>Open your workspace</h2>
          <div className="role-options" role="group" aria-label="Select role">
            {roles.map((option) => (
              <button
                key={option.id}
                type="button"
                className="role-option"
                aria-pressed={role === option.id}
                disabled={busy}
                onClick={() => {
                  setRole(option.id);
                  setAccount(accounts[option.id][0].id);
                }}
              >
                <strong>{option.label}</strong>
                <span>{option.description}</span>
              </button>
            ))}
          </div>
          <label>
            Demo account
            <select
              value={account}
              disabled={busy}
              onChange={(event) => setAccount(event.target.value)}
            >
              {accounts[role].map((option) => (
                <option key={option.id} value={option.id}>
                  {option.label}
                </option>
              ))}
            </select>
          </label>
          <button disabled={busy}>
            {busy ? "Opening workspace…" : "Continue as demo account"}
          </button>
          {error && (
            <p className="notice error" role="alert">
              {error}
            </p>
          )}
        </form>
      </div>
    </main>
  );
}

function Dashboard({
  account,
  session,
  signOut,
}: {
  account: string;
  session: Workspace;
  signOut: () => void;
}) {
  const [labs, setLabs] = useState(session.labs);
  const [active, setActive] = useState("");
  const [creating, setCreating] = useState(false);
  const [notice, setNotice] = useState("");
  const api: Api = useCallback(
    (path, init) => request(account, path, init),
    [account],
  );
  const refresh = async () =>
    setLabs((await api<Workspace>("/workspace")).labs);
  const label =
    accounts[session.role].find((item) => item.id === account)?.label ??
    session.userId;
  const canManage = session.role !== "student";

  return (
    <div className="workspace">
      <aside className="sidebar">
        <div className="brand">
          <span aria-hidden="true">&lt;/&gt;</span> LeeTKOB
        </div>
        <nav aria-label="Workspace">
          <button
            className={!active && !creating ? "selected" : ""}
            onClick={() => {
              setActive("");
              setCreating(false);
            }}
          >
            Labs
          </button>
          {canManage && (
            <button
              className={creating ? "selected" : ""}
              onClick={() => {
                setActive("");
                setCreating(true);
              }}
            >
              Create lab
            </button>
          )}
        </nav>
        <div className="profile">
          <strong>{label}</strong>
          <span>{roles.find((item) => item.id === session.role)?.label}</span>
          <button className="quiet" onClick={signOut}>
            Switch account
          </button>
        </div>
      </aside>
      <main className="workspace-main">
        {notice && (
          <p role="alert" className="notice error">
            {notice}
          </p>
        )}
        {creating ? (
          <LabForm
            classes={session.classIds}
            create={async (payload) => {
              const lab = await api<Lab>("/labs", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: payload,
              });
              setLabs((old) => [lab, ...old]);
              setCreating(false);
              setActive(lab.id);
            }}
          />
        ) : active ? (
          <>
            <button className="quiet back" onClick={() => setActive("")}>
              ← All labs
            </button>
            <LabView
              key={active}
              id={active}
              api={api}
              role={session.role}
              refresh={refresh}
            />
          </>
        ) : (
          <>
            <header className="page-header">
              <div>
                <p className="eyebrow">Workspace</p>
                <h1>Labs</h1>
              </div>
              <button
                className="quiet"
                onClick={() => {
                  setNotice("");
                  void refresh().catch((err) => setNotice(message(err)));
                }}
              >
                Refresh list
              </button>
            </header>
            {labs.length ? (
              <div className="lab-grid">
                {labs.map((lab) => (
                  <section className="panel lab-card" key={lab.id}>
                    <div className="row">
                      <span className="muted">{lab.classId}</span>
                      <span className="badge" data-status={phase(lab)}>
                        {phase(lab)}
                      </span>
                    </div>
                    <h2>{lab.title || "Untitled lab"}</h2>
                    <p className="muted">Closes {date(lab.closesAt)}</p>
                    <button
                      className="quiet"
                      onClick={() => setActive(lab.id)}
                      aria-label={`Open ${lab.title || "Untitled lab"}`}
                    >
                      Open lab →
                    </button>
                  </section>
                ))}
              </div>
            ) : (
              <div className="panel empty">
                <h2>No labs available</h2>
                <p>
                  {canManage
                    ? "Create a lab for one of your classes."
                    : "Labs appear here when they open for your class."}
                </p>
              </div>
            )}
          </>
        )}
      </main>
    </div>
  );
}

type StaffSubmission = {
  id: string;
  studentId: string;
  filename: string;
  status: string;
  createdAt: string;
  result?: string;
};
type SubmissionSource = StaffSubmission & {
  source: string;
  testResults?: string[];
};

function SourcePanel({ item }: { item: SubmissionSource }) {
  return (
    <section className="source-panel" aria-label="Submission source">
      <div className="row">
        <h2>{item.filename}</h2>
        <span className="badge" data-status={item.result || item.status}>
          {item.result || item.status}
        </span>
      </div>
      <p className="muted">
        {item.studentId} · {date(item.createdAt)}
      </p>
      {item.testResults?.length ? (
        <p className="muted">
          {item.testResults.filter((status) => status === "accepted").length}/
          {item.testResults.length} tests accepted
        </p>
      ) : null}
      <pre aria-label="C++ source code" tabIndex={0}>
        <code>
          {item.source
            .split(/\r?\n/)
            .map((line, index) => `${String(index + 1).padStart(4)}: ${line}`)
            .join("\n")}
        </code>
      </pre>
    </section>
  );
}

function StudentAppeals({ items }: { items?: Appeal[] }) {
  return items?.length ? (
    <div>
      {items.map((item) => (
        <article className="record" key={item.id}>
          <strong>Status: {item.status}</strong>
          <p>Your explanation: {item.explanation}</p>
          {item.decisionReason && <p>TA reason: {item.decisionReason}</p>}
          {item.decidedAt && (
            <p className="muted">
              {item.decidedBy} · {date(item.decidedAt)} · {item.priorDeduction}{" "}
              → {item.newDeduction} pts
            </p>
          )}
        </article>
      ))}
    </div>
  ) : null;
}

function LabView({
  id,
  role,
  api,
  refresh,
}: {
  id: string;
  role: Role;
  api: Api;
  refresh: () => Promise<void>;
}) {
  const path = `/labs/${id}`;
  const [lab, setLab] = useState<Detail>();
  const [now, setNow] = useState(() => Date.now());
  const [tab, setTab] = useState("Assignment");
  const [history, setHistory] = useState<Submission[]>([]);
  const [selected, setSelected] = useState("");
  const [submission, setSubmission] = useState<Submission>();
  const [reviews, setReviews] = useState<Review[]>([]);
  const [appeals, setAppeals] = useState<Appeal[]>([]);
  const [staffSubmissions, setStaffSubmissions] = useState<StaffSubmission[]>(
    [],
  );
  const [submissionStudent, setSubmissionStudent] = useState("");
  const [reviewStudent, setReviewStudent] = useState("");
  const [source, setSource] = useState<{
    item: SubmissionSource;
    key: string;
  }>();
  const submissionStudents = [
    ...new Set(staffSubmissions.map((item) => item.studentId)),
  ].sort();
  const reviewStudents = [
    ...new Set(reviews.map((item) => item.studentId)),
  ].sort();
  const visibleSubmissions = staffSubmissions.filter(
    (item) => !submissionStudent || item.studentId === submissionStudent,
  );
  const visibleReviews = reviews.filter(
    (item) => !reviewStudent || item.studentId === reviewStudent,
  );
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState("");
  const student = role === "student";
  const tabs = student
    ? ["Assignment", "Submissions", "Appeals"]
    : ["Assignment", "Student submissions", "Review queue", "Appeals"];

  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 30000);
    return () => clearInterval(timer);
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    const init = { signal: controller.signal };
    void api<Detail>(path, init)
      .then(setLab)
      .catch((err) => {
        if (!controller.signal.aborted) setError(message(err));
      });
    if (student)
      void api<Submission[]>(`${path}/my-submissions`, init)
        .then(setHistory)
        .catch((err) => {
          if (!controller.signal.aborted) setError(message(err));
        });
    return () => controller.abort();
  }, [api, path, student]);

  useEffect(() => {
    if (!selected) return;
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    async function poll() {
      try {
        const result = await api<Submission>(`/submissions/${selected}`, {
          signal: controller.signal,
        });
        if (!controller.signal.aborted) {
          setSubmission(result);
          setHistory((items) =>
            items.map((item) =>
              item.id === result.id ? { ...item, ...result } : item,
            ),
          );
          if (
            result.status !== "judged" ||
            (!lab?.published && result.score === undefined) ||
            result.appeals?.some((item) => item.status === "pending")
          ) {
            timer = setTimeout(poll, 1800);
          }
        }
      } catch (err) {
        if (!controller.signal.aborted) setError(message(err));
      }
    }
    void poll();
    return () => {
      controller.abort();
      clearTimeout(timer);
    };
  }, [api, selected, lab?.published]);

  async function run(action: () => Promise<void>) {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await action();
    } catch (err) {
      setError(message(err));
    } finally {
      setBusy(false);
    }
  }
  async function loadReviews() {
    setReviews((await api<{ items: Review[] }>(`${path}/review-queue`)).items);
  }
  async function loadStaffSubmissions() {
    setStaffSubmissions(
      await api<StaffSubmission[]>(`${path}/staff-submissions`),
    );
  }
  function showSource(submissionId: string, key: string) {
    if (source?.key === key && source.item.id === submissionId) {
      setSource(undefined);
      return;
    }
    setSource(undefined);
    void run(async () => {
      const item = await api<SubmissionSource>(
        `${path}/staff-submissions/${encodeURIComponent(submissionId)}`,
      );
      setSource({ item, key });
    });
  }
  async function loadAppeals() {
    if (student) {
      const id = selected || history[0]?.id;
      if (id) {
        setSelected(id);
        setSubmission(await api<Submission>(`/submissions/${id}`));
      }
      return;
    }
    setAppeals((await api<{ items: Appeal[] }>(`${path}/appeals`)).items);
  }
  function openTab(name: string) {
    if (name !== tab) setSource(undefined);
    setTab(name);
    if (name === "Student submissions") void run(loadStaffSubmissions);
    if (name === "Review queue") void run(loadReviews);
    if (name === "Appeals") void run(loadAppeals);
    if (name === "Submissions")
      void run(async () => {
        setHistory(await api<Submission[]>(`${path}/my-submissions`));
        if (selected)
          setSubmission(await api<Submission>(`/submissions/${selected}`));
      });
  }
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    void run(async () => {
      const queued = await api<Submission>(`${path}/submissions`, {
        method: "POST",
        body: data,
        headers: { "Idempotency-Key": crypto.randomUUID() },
      });
      setHistory((items) => [queued, ...items]);
      setSubmission(queued);
      setSelected(queued.id);
      setTab("Submissions");
    });
  }

  if (!lab)
    return error ? (
      <p className="notice error" role="alert">
        {error}
      </p>
    ) : (
      <p role="status">Loading lab…</p>
    );
  return (
    <>
      <header className="page-header">
        <div>
          <p className="eyebrow">{lab.classId}</p>
          <h1>{lab.title || "Lab assignment"}</h1>
        </div>
        <span className="badge" data-status={phase(lab)}>
          {phase(lab)}
        </span>
      </header>
      <nav className="tabs" aria-label="Lab sections">
        {tabs.map((name) => (
          <button
            key={name}
            className="quiet"
            aria-current={name === tab ? "page" : undefined}
            disabled={busy}
            onClick={() => openTab(name)}
          >
            {name}
          </button>
        ))}
      </nav>
      {error && (
        <p className="notice error" role="alert">
          {error}
        </p>
      )}
      {notice && (
        <p className="notice" role="status">
          {notice}
        </p>
      )}
      {tab === "Assignment" && (
        <div className="detail-grid">
          <section className="panel">
            <h2>Assignment</h2>
            <pre className="statement">{lab.statement}</pre>
          </section>
          <section className="panel">
            <h2>Constraints</h2>
            <ul className="constraint-list">
              {lab.constraints.map((item) => (
                <li key={item.id}>
                  <strong>
                    {item.id} · {item.deduction} pts
                  </strong>
                  <p>{item.text}</p>
                </li>
              ))}
            </ul>
            <p className="muted">Closes {date(lab.closesAt)}</p>
            {student && phase(lab) === "Open" && (
              <form className="stack" onSubmit={submit}>
                <label>
                  C++ source
                  <input
                    name="file"
                    type="file"
                    accept=".cpp,.cc,.cxx,.h,.hpp"
                    required
                  />
                </label>
                <p className="muted">
                  Hard rules and a model review submitted code with comments and
                  student identity removed. A TA confirms deductions.
                </p>
                <button disabled={busy}>Submit solution</button>
              </form>
            )}
          </section>
        </div>
      )}
      {tab === "Submissions" && (
        <div className="detail-grid">
          <section className="panel">
            <h2>Your submissions</h2>
            {history.length === 0 && (
              <p className="muted">No submissions yet.</p>
            )}
            <div className="history">
              {history.map((item) => (
                <button
                  key={item.id}
                  className="quiet"
                  aria-pressed={selected === item.id}
                  onClick={() => {
                    setSubmission(undefined);
                    setSelected(item.id);
                  }}
                  disabled={selected === item.id}
                >
                  <span>{item.filename}</span>
                  <span className="muted">{item.result || item.status}</span>
                </button>
              ))}
            </div>
          </section>
          <section className="panel">
            <h2>Judge result</h2>
            {submission ? (
              <>
                <div className="row">
                  <p className="muted">Submission {submission.id}</p>
                  <button
                    className="quiet"
                    disabled={busy}
                    onClick={() =>
                      void run(async () =>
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
                <p
                  className="badge"
                  role="status"
                  data-status={submission.result || submission.status}
                >
                  {submission.result || submission.status}
                </p>
                {submission.testResults?.map((result, index) => (
                  <div className="test-row" key={index}>
                    <span>Test {index + 1}</span>
                    <span>{result}</span>
                  </div>
                ))}
                {submission.deductionApplied !== undefined && (
                  <>
                    <h3>
                      Published deduction: {submission.deductionApplied} points
                    </h3>
                    {submission.score !== undefined && (
                      <p>Published mark: {submission.score}/10</p>
                    )}
                    {submission.deductions?.map((item) => (
                      <article className="record" key={item.verdictId}>
                        <strong>{item.constraintText}</strong>
                        <p>Deduction: {item.amount} points</p>
                        {item.reason && <p>Reason: {item.reason}</p>}
                        <EvidenceBlock evidence={item.evidence} />
                        {!submission.appeals?.some(
                          (appeal) => appeal.verdictId === item.verdictId,
                        ) &&
                          (!lab.publishedAt ||
                            now <= Date.parse(lab.publishedAt) + 604800000) && (
                            <form
                              className="stack"
                              onSubmit={(event) => {
                                event.preventDefault();
                                const data = new FormData(event.currentTarget);
                                void run(async () => {
                                  await api(
                                    `/verdicts/${item.verdictId}/appeals`,
                                    post({
                                      explanation: data.get("explanation"),
                                    }),
                                  );
                                  setSubmission(
                                    await api<Submission>(
                                      `/submissions/${submission.id}`,
                                    ),
                                  );
                                  setNotice("Appeal submitted.");
                                });
                              }}
                            >
                              <label>
                                Appeal explanation
                                <textarea
                                  name="explanation"
                                  required
                                  maxLength={2000}
                                  rows={2}
                                />
                              </label>
                              <button disabled={busy}>
                                Appeal this deduction
                              </button>
                            </form>
                          )}
                      </article>
                    ))}
                    <StudentAppeals items={submission.appeals} />
                  </>
                )}
              </>
            ) : (
              <p className="muted">
                {selected
                  ? "Loading result…"
                  : "Select a submission to view the result."}
              </p>
            )}
          </section>
        </div>
      )}
      {tab === "Student submissions" && !student && (
        <div className="detail-grid staff-submissions">
          <section className="panel">
            <div className="row">
              <h2>Student submissions</h2>
              <button
                className="quiet"
                disabled={busy}
                onClick={() => void run(loadStaffSubmissions)}
              >
                Refresh submissions
              </button>
            </div>
            <label>
              Filter submissions by student
              <select
                value={submissionStudent}
                onChange={(event) => {
                  setSubmissionStudent(event.target.value);
                  setSource(undefined);
                }}
              >
                <option value="">All students</option>
                {submissionStudents.map((id) => (
                  <option key={id}>{id}</option>
                ))}
              </select>
            </label>
            <div className="history">
              {visibleSubmissions.map((item) => (
                <button
                  className="quiet staff-file"
                  key={item.id}
                  disabled={busy}
                  aria-pressed={source?.item.id === item.id}
                  onClick={() => showSource(item.id, "listing")}
                >
                  <strong>{item.filename}</strong>
                  <span className="muted">
                    {item.studentId} · {date(item.createdAt)}
                  </span>
                  <span
                    className="badge"
                    data-status={item.result || item.status}
                  >
                    {item.result || item.status}
                  </span>
                </button>
              ))}
              {!visibleSubmissions.length && (
                <p className="muted">No submissions for this selection.</p>
              )}
            </div>
          </section>
          {source?.key === "listing" ? (
            <SourcePanel item={source.item} />
          ) : (
            <section className="panel empty">
              <h2>Submission source</h2>
              <p>Select a submission to inspect its file.</p>
            </section>
          )}
        </div>
      )}
      {tab === "Review queue" && (
        <section className="panel">
          <div className="row">
            <div>
              <h2>Review queue</h2>
              <p className="muted">
                {reviews.filter((item) => !item.reviewed).length} pending in
                this queue
              </p>
            </div>
            <button
              className="quiet"
              disabled={busy}
              onClick={() => void run(loadReviews)}
            >
              Refresh queue
            </button>
            <button
              disabled={busy || lab.published || phase(lab) !== "Closed"}
              onClick={() =>
                void run(async () => {
                  await api(`${path}/publish`, { method: "POST" });
                  setLab({ ...lab, published: true });
                  setNotice("Lab published.");
                  await refresh();
                })
              }
            >
              Publish lab
            </button>
          </div>
          {reviewStudents.length > 0 && (
            <label className="student-filter">
              Filter review queue by student
              <select
                value={reviewStudent}
                onChange={(event) => {
                  setReviewStudent(event.target.value);
                  setSource(undefined);
                }}
              >
                <option value="">All students</option>
                {reviewStudents.map((id) => (
                  <option key={id}>{id}</option>
                ))}
              </select>
            </label>
          )}
          {!reviews.length && (
            <p className="muted">No constraint verdicts in the queue.</p>
          )}
          {reviews.length > 0 && !visibleReviews.length && (
            <p className="muted">No verdicts for this student.</p>
          )}
          {visibleReviews.map((item) => (
            <article className="record" key={item.verdictId}>
              <div className="row">
                <strong>
                  {item.constraintId} · {item.constraintText}
                </strong>
                <span className="badge" data-status={item.verdict}>
                  {item.verdict}
                </span>
              </div>
              <p className="muted">
                {item.studentId} · {item.submissionId} · Default deduction{" "}
                {item.defaultDeduction} pts
              </p>
              {item.reason === "lab_cost_cap" && (
                <p>The lab budget could not cover another model call.</p>
              )}
              <EvidenceBlock evidence={item.evidence} />
              <div className="actions source-actions">
                <button
                  className="quiet"
                  disabled={busy}
                  onClick={() => showSource(item.submissionId, item.verdictId)}
                >
                  {source?.key === item.verdictId
                    ? "Hide source file"
                    : "View source file"}
                </button>
              </div>
              {source?.key === item.verdictId && (
                <SourcePanel item={source.item} />
              )}
              {lab.published ? (
                <p>Confirmed deduction: {item.appliedDeduction} pts</p>
              ) : (
                <form
                  className="review-form"
                  onSubmit={(event) => {
                    event.preventDefault();
                    const data = new FormData(event.currentTarget);
                    void run(async () => {
                      await api(
                        `/verdicts/${item.verdictId}/review`,
                        post({
                          verdict: data.get("verdict"),
                          evidence:
                            data.get("line") && data.get("evidence")
                              ? [
                                  {
                                    line: Number(data.get("line")),
                                    text: data.get("evidence"),
                                  },
                                ]
                              : [],
                          reason: data.get("reason"),
                        }),
                      );
                      await loadReviews();
                      setNotice("Review saved.");
                    });
                  }}
                >
                  <label>
                    TA decision
                    <select
                      name="verdict"
                      defaultValue={
                        item.verdict === "unsure" ? "" : item.verdict
                      }
                      required
                    >
                      <option value="" disabled>
                        Choose a decision
                      </option>
                      <option value="pass">Pass · 0 points</option>
                      <option value="violation">
                        Violation · {item.defaultDeduction} points
                      </option>
                    </select>
                  </label>
                  <label>
                    Evidence line
                    <input name="line" type="number" min="1" />
                  </label>
                  <label>
                    Code at that line
                    <input name="evidence" />
                  </label>
                  <label>
                    Reason for student
                    <input
                      name="reason"
                      maxLength={2000}
                      defaultValue={item.reviewed ? item.reason : undefined}
                      required
                    />
                  </label>
                  <button disabled={busy}>
                    {item.reviewed ? "Update review" : "Confirm review"}
                  </button>
                </form>
              )}
            </article>
          ))}
        </section>
      )}
      {tab === "Appeals" && (
        <section className="panel">
          <div className="row">
            <h2>{student ? "Your appeals" : "Lab appeals"}</h2>
            <button
              className="quiet"
              disabled={busy}
              onClick={() => void run(loadAppeals)}
            >
              Refresh appeals
            </button>
          </div>
          {student && <StudentAppeals items={submission?.appeals} />}
          {!student && !appeals.length && (
            <p className="muted">No pending appeals for this lab.</p>
          )}
          {!student &&
            appeals.map((item) => (
              <article className="record" key={item.verdictId}>
                <div className="row">
                  <strong>
                    {item.studentId} · {item.priorDeduction} pts
                  </strong>
                  <span className="badge" data-status={item.status}>
                    {item.status}
                  </span>
                </div>
                <p className="muted">
                  {date(item.createdAt)} · {item.submissionId}
                </p>
                <p>{item.explanation}</p>
                {!student && (
                  <>
                    <div className="actions source-actions">
                      <button
                        className="quiet"
                        disabled={busy}
                        onClick={() =>
                          showSource(item.submissionId, item.verdictId)
                        }
                      >
                        {source?.key === item.verdictId
                          ? "Hide source file"
                          : "View source file"}
                      </button>
                    </div>
                    {source?.key === item.verdictId && (
                      <SourcePanel item={source.item} />
                    )}
                  </>
                )}
                {item.decidedAt && (
                  <p>
                    <strong>
                      {item.decidedBy} · {date(item.decidedAt)}
                    </strong>
                    <br />
                    {item.decisionReason}
                  </p>
                )}
                {item.status === "pending" && (
                  <form
                    className="stack"
                    onSubmit={(event) => {
                      event.preventDefault();
                      const data = new FormData(event.currentTarget);
                      void run(async () => {
                        await api(
                          `/appeals/${item.id}/decision`,
                          post({
                            decision: data.get("decision"),
                            reason: data.get("reason"),
                          }),
                        );
                        await loadAppeals();
                        setNotice("Appeal decision saved.");
                      });
                    }}
                  >
                    <label>
                      Decision
                      <select name="decision">
                        <option value="accepted">
                          Accept and remove deduction
                        </option>
                        <option value="rejected">Reject appeal</option>
                      </select>
                    </label>
                    <label>
                      Decision reason
                      <textarea
                        name="reason"
                        maxLength={2000}
                        rows={2}
                        required
                      />
                    </label>
                    <button disabled={busy}>Save decision</button>
                  </form>
                )}
              </article>
            ))}
        </section>
      )}
    </>
  );
}
