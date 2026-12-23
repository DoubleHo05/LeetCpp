import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import Home from "./page";

const lab = {
  id: "lab",
  title: "Merge sort",
  statement: "Sort the input",
  constraints: [{ id: "C1", text: "Do not call sort", deduction: 3 }],
};
const unpublished = {
  id: "sub",
  status: "judged",
  result: "accepted",
  testResults: ["AC"],
};
const published = {
  ...unpublished,
  deductionApplied: 3,
  score: 7,
  deductions: [
    {
      verdictId: "v1",
      constraintId: "C1",
      constraintText: "Do not call sort",
      amount: 3,
      evidence: [{ line: 4, text: "sort(a.begin(), a.end());" }],
      reason: "Line 4 calls sort",
    },
  ],
  appeals: [],
};

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

async function openLab(account: string) {
  render(<Home />);
  fireEvent.change(screen.getByLabelText("Demo account"), {
    target: { value: account },
  });
  fireEvent.change(screen.getByLabelText("Lab ID"), {
    target: { value: "lab" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Open lab" }));
  await screen.findByRole("heading", { name: "Merge sort" });
}

async function openSubmission() {
  fireEvent.change(screen.getByLabelText("Open a previous submission by ID"), {
    target: { value: "sub" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Open submission" }));
  await screen.findByText("Submission sub");
}

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("Lab and submission browsing", () => {
  it("lets a TA reopen a lab and a student reopen their submission without IDs", async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const path = String(input);
      if (path === "/judge-api/labs")
        return json({
          items: [
            {
              id: "lab",
              classId: "class-a",
              title: "Merge sort",
              closesAt: "2100-01-01T00:00:00Z",
              published: false,
            },
          ],
        });
      if (path === "/judge-api/labs/lab") return json(lab);
      if (path === "/judge-api/labs/lab/submissions")
        return json({
          items: [
            {
              id: "sub",
              filename: "sort.cpp",
              status: "judged",
              result: "accepted",
              createdAt: "2026-12-23T00:00:00Z",
            },
          ],
        });
      if (path === "/judge-api/submissions/sub") return json(unpublished);
      throw new Error(`Unexpected request: ${path}`);
    });
    vi.stubGlobal("fetch", fetchMock);

    render(<Home />);
    fireEvent.change(screen.getByLabelText("Demo account"), {
      target: { value: "ta-class-a" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Show labs" }));
    fireEvent.click(
      await screen.findByRole("button", { name: "Open Merge sort" }),
    );
    await screen.findByRole("heading", { name: "Merge sort" });

    fireEvent.change(screen.getByLabelText("Demo account"), {
      target: { value: "student-1" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Show labs" }));
    fireEvent.click(
      await screen.findByRole("button", { name: "Open Merge sort" }),
    );
    await screen.findByRole("heading", { name: "Merge sort" });
    fireEvent.click(
      screen.getByRole("button", { name: "Show my submissions" }),
    );
    fireEvent.click(
      await screen.findByRole("button", { name: "Open sort.cpp" }),
    );
    await screen.findByText("Submission sub");
  });
});

describe("PA#5 student results", () => {
  it("keeps deductions private until polling sees Publish, then shows their evidence", async () => {
    let reads = 0;
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const path = String(input);
      if (path === "/judge-api/labs/lab") return json(lab);
      if (path === "/judge-api/submissions/sub") {
        reads++;
        return json(reads < 3 ? unpublished : published);
      }
      throw new Error(`Unexpected request: ${path}`);
    });
    vi.stubGlobal("fetch", fetchMock);

    await openLab("student-1");
    await openSubmission();
    await waitFor(() => expect(reads).toBe(2));
    expect(screen.getByText("judged · accepted")).toBeInTheDocument();
    expect(screen.queryByText(/Published mark:/)).not.toBeInTheDocument();
    expect(screen.queryByText(/Deduction:/)).not.toBeInTheDocument();

    await waitFor(() => expect(reads).toBe(3), { timeout: 3000 });
    expect(await screen.findByText("Published mark: 7/10")).toBeInTheDocument();
    expect(screen.getByText("Deduction: 3 points")).toBeInTheDocument();
    expect(screen.getByText("Reason: Line 4 calls sort")).toBeInTheDocument();
    expect(
      screen.getByText("4: sort(a.begin(), a.end());"),
    ).toBeInTheDocument();
  });

  it("submits an appeal and displays the refreshed decision", async () => {
    const decided = {
      ...published,
      appeals: [
        {
          id: "a1",
          verdictId: "v1",
          submissionId: "sub",
          explanation: "This line is in an unused helper",
          status: "rejected",
          decisionReason: "The helper is called",
          decidedBy: "ta-alice",
          decidedAt: "2026-12-23T01:00:00Z",
          priorDeduction: 3,
          newDeduction: 3,
        },
      ],
    };
    let appealSent = false;
    const fetchMock = vi.fn(
      async (input: RequestInfo | URL, init?: RequestInit) => {
        const path = String(input);
        if (path === "/judge-api/labs/lab") return json(lab);
        if (path === "/judge-api/verdicts/v1/appeals") {
          expect(init?.method).toBe("POST");
          expect(JSON.parse(String(init?.body))).toEqual({
            explanation: "This line is in an unused helper",
          });
          appealSent = true;
          return json({ id: "a1" }, 201);
        }
        if (path === "/judge-api/submissions/sub")
          return json(appealSent ? decided : published);
        throw new Error(`Unexpected request: ${path}`);
      },
    );
    vi.stubGlobal("fetch", fetchMock);

    await openLab("student-1");
    await openSubmission();
    fireEvent.change(screen.getByLabelText("Appeal explanation"), {
      target: { value: "This line is in an unused helper" },
    });
    fireEvent.click(
      screen.getByRole("button", { name: "Appeal this deduction" }),
    );
    await screen.findByText("Status: rejected");
    expect(
      screen.getByText("TA reason: The helper is called"),
    ).toBeInTheDocument();
    expect(screen.getByText("Published mark: 7/10")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Appeal this deduction" }),
    ).not.toBeInTheDocument();
  });

  it("shows the revised mark after an appeal is accepted", async () => {
    const accepted = {
      ...published,
      deductionApplied: 0,
      score: 10,
      deductions: [],
      appeals: [
        {
          id: "a1",
          verdictId: "v1",
          submissionId: "sub",
          explanation: "This constraint is satisfied",
          status: "accepted",
          decisionReason: "Confirmed on review",
          decidedBy: "ta-alice",
          decidedAt: "2026-12-23T01:00:00Z",
          priorDeduction: 3,
          newDeduction: 0,
        },
      ],
    };
    let reads = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const path = String(input);
        if (path === "/judge-api/labs/lab") return json(lab);
        if (path === "/judge-api/submissions/sub")
          return json(++reads < 3 ? published : accepted);
        throw new Error(`Unexpected request: ${path}`);
      }),
    );

    await openLab("student-1");
    await openSubmission();
    await waitFor(() => expect(reads).toBe(2));
    expect(screen.getByText("Published mark: 7/10")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Refresh submission" }));
    expect(
      await screen.findByText("Published mark: 10/10"),
    ).toBeInTheDocument();
    expect(screen.getByText("Status: accepted")).toBeInTheDocument();
    expect(
      screen.getByText("TA reason: Confirmed on review"),
    ).toBeInTheDocument();
    expect(screen.queryByText("Deduction: 3 points")).not.toBeInTheDocument();
  });

  it("does not restore another student's result from an in-flight poll", async () => {
    let finishPoll: ((response: Response) => void) | undefined;
    let reads = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const path = String(input);
        if (path === "/judge-api/labs/lab") return json(lab);
        if (path === "/judge-api/submissions/sub") {
          reads++;
          if (reads === 1) return json(published);
          return new Promise<Response>((resolve) => {
            finishPoll = resolve;
          });
        }
        throw new Error(`Unexpected request: ${path}`);
      }),
    );

    await openLab("student-1");
    await openSubmission();
    await waitFor(() => expect(finishPoll).toBeDefined());
    fireEvent.change(screen.getByLabelText("Demo account"), {
      target: { value: "student-2" },
    });
    finishPoll?.(json(published));
    await waitFor(() =>
      expect(screen.queryByText("Submission sub")).not.toBeInTheDocument(),
    );
    expect(screen.queryByText("Published mark: 7/10")).not.toBeInTheDocument();
  });
});

describe("PA#5 TA review", () => {
  it("sends a verdict with evidence and no client-selected deduction", async () => {
    let reviewed = false;
    const fetchMock = vi.fn(
      async (input: RequestInfo | URL, init?: RequestInit) => {
        const path = String(input);
        if (path === "/judge-api/labs/lab") return json(lab);
        if (path === "/judge-api/submissions/sub")
          return json({
            id: "sub",
            status: "judged",
            code: "int main() {\n  int x = 0;\n  x++;\n  sort(a.begin(), a.end());\n}",
          });
        if (path === "/judge-api/labs/lab/review-queue")
          return json({
            items: reviewed
              ? []
              : [
                  {
                    verdictId: "v1",
                    submissionId: "sub",
                    constraintId: "C1",
                    constraintText: "Do not call sort",
                    verdict: "unsure",
                    evidence: [],
                    defaultDeduction: 3,
                    appliedDeduction: 0,
                    reviewed: false,
                  },
                ],
          });
        if (path === "/judge-api/verdicts/v1/review") {
          expect(init?.method).toBe("POST");
          const body = JSON.parse(String(init?.body));
          expect(body).toEqual({
            verdict: "violation",
            evidence: [{ line: 4, text: "sort(a.begin(), a.end());" }],
            reason: "Line 4 calls sort",
          });
          expect(body).not.toHaveProperty("deduction");
          reviewed = true;
          return json({ verdictId: "v1", reviewed: true });
        }
        throw new Error(`Unexpected request: ${path}`);
      },
    );
    vi.stubGlobal("fetch", fetchMock);

    await openLab("ta-class-a");
    fireEvent.click(screen.getByRole("button", { name: "Load review queue" }));
    await screen.findByRole("heading", { name: "C1 · unsure" });
    fireEvent.click(screen.getByRole("button", { name: "View code for sub" }));
    expect(await screen.findByLabelText("Code for sub")).toHaveTextContent(
      "4: sort(a.begin(), a.end());",
    );
    fireEvent.change(screen.getByLabelText("TA decision"), {
      target: { value: "violation" },
    });
    fireEvent.change(screen.getByLabelText(/Evidence line/), {
      target: { value: "4" },
    });
    fireEvent.change(screen.getByLabelText("Code at that line"), {
      target: { value: "sort(a.begin(), a.end());" },
    });
    fireEvent.change(screen.getByLabelText("Reason for student"), {
      target: { value: "Line 4 calls sort" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Confirm review" }));
    await screen.findByText("No constraint verdicts yet.");
    expect(reviewed).toBe(true);
  });
});
