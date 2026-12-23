import { useState, type FormEvent } from "react";

function localTime(offset: number) {
  const value = new Date(Date.now() + offset);
  return new Date(value.getTime() - value.getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 16);
}

export function LabForm({
  classes,
  create,
}: {
  classes: string[];
  create: (payload: string) => Promise<void>;
}) {
  const [tests, setTests] = useState(1);
  const [constraints, setConstraints] = useState(1);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function save(event: FormEvent<HTMLFormElement>, fromFile: boolean) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    setBusy(true);
    setError("");
    try {
      if (fromFile) {
        const file = data.get("lab");
        if (file instanceof File && file.size) await create(await file.text());
      } else {
        await create(
          JSON.stringify({
            title: data.get("title"),
            statement: data.get("statement"),
            classId: data.get("classId"),
            opensAt: new Date(String(data.get("opensAt"))).toISOString(),
            closesAt: new Date(String(data.get("closesAt"))).toISOString(),
            tests: Array.from({ length: tests }, (_, i) => ({
              input: data.get(`input-${i}`),
              expectedOutput: data.get(`output-${i}`),
            })),
            constraints: Array.from({ length: constraints }, (_, i) => ({
              id: `C${i + 1}`,
              text: data.get(`rule-${i}`),
              deduction: Number(data.get(`deduction-${i}`)),
            })),
          }),
        );
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not create the lab");
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <header className="page-header">
        <h1>Create a lab</h1>
      </header>
      {error && (
        <p className="notice error" role="alert">
          {error}
        </p>
      )}
      <form
        className="panel stack"
        onSubmit={(event) => void save(event, false)}
      >
        <div className="form-grid">
          <label>
            Title
            <input name="title" required />
          </label>
          <label>
            Class
            <select name="classId" required>
              {classes.map((id) => (
                <option key={id}>{id}</option>
              ))}
            </select>
          </label>
          <label>
            Opens at
            <input
              name="opensAt"
              type="datetime-local"
              required
              defaultValue={localTime(-60000)}
            />
          </label>
          <label>
            Closes at
            <input
              name="closesAt"
              type="datetime-local"
              required
              defaultValue={localTime(3600000)}
            />
          </label>
        </div>
        <label>
          Problem statement
          <textarea name="statement" rows={5} required />
        </label>
        <h2>Tests</h2>
        {Array.from({ length: tests }, (_, index) => (
          <fieldset className="form-grid" key={index}>
            <legend>Test {index + 1}</legend>
            <label>
              Input
              <textarea name={`input-${index}`} rows={2} />
            </label>
            <label>
              Expected output
              <textarea name={`output-${index}`} rows={2} />
            </label>
          </fieldset>
        ))}
        <div className="actions">
          <button
            type="button"
            className="quiet"
            disabled={tests >= 32 || busy}
            onClick={() => setTests(tests + 1)}
          >
            Add test
          </button>
          {tests > 1 && (
            <button
              type="button"
              className="quiet"
              disabled={busy}
              onClick={() => setTests(tests - 1)}
            >
              Remove last test
            </button>
          )}
        </div>
        <h2>Constraints</h2>
        {Array.from({ length: constraints }, (_, index) => (
          <fieldset className="review-form" key={index}>
            <legend>Constraint C{index + 1}</legend>
            <label>
              Constraint text
              <textarea name={`rule-${index}`} rows={2} required />
            </label>
            <label>
              Deduction
              <input
                name={`deduction-${index}`}
                type="number"
                min="0"
                max="10"
                step="0.01"
                required
              />
            </label>
          </fieldset>
        ))}
        <div className="actions">
          <button
            type="button"
            className="quiet"
            disabled={constraints >= 16 || busy}
            onClick={() => setConstraints(constraints + 1)}
          >
            Add constraint
          </button>
          {constraints > 1 && (
            <button
              type="button"
              className="quiet"
              disabled={busy}
              onClick={() => setConstraints(constraints - 1)}
            >
              Remove last constraint
            </button>
          )}
        </div>
        <div>
          <button disabled={busy}>Create lab</button>
        </div>
      </form>
      <form
        className="panel stack import-form"
        onSubmit={(event) => void save(event, true)}
      >
        <h2>Import Lab JSON</h2>
        <label>
          Lab JSON
          <input
            name="lab"
            type="file"
            accept=".json,application/json"
            required
          />
        </label>
        <div>
          <button className="quiet" disabled={busy}>
            Import lab
          </button>
        </div>
      </form>
    </>
  );
}
