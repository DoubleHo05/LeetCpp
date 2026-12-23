import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import Home from "./page";

const lab = {
  id: "lab-1",
  classId: "class-a",
  title: "Merge sort",
  published: false,
  opensAt: "2000-01-01T00:00:00Z",
  closesAt: "2100-01-01T00:00:00Z",
  statement: "Sort the sequence.",
  constraints: [],
};
const submission = {
  id: "sub-1",
  filename: "answer.cpp",
  status: "judged",
  result: "accepted",
  createdAt: lab.opensAt,
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function mockApi(role: "ta" | "student", result = submission) {
  const fetchMock = vi.fn(async (url: string) => {
    const data: Record<string, unknown> = {
      "/judge-api/workspace": {
        role,
        userId: role,
        classIds: ["class-a"],
        labs: [lab],
      },
      "/judge-api/labs/lab-1": lab,
      "/judge-api/labs/lab-1/my-submissions": [submission],
      "/judge-api/submissions/sub-1": result,
      "/judge-api/labs/lab-1/review-queue": { items: [] },
    };
    return data[url] === undefined
      ? Response.json({}, { status: 404 })
      : Response.json(data[url]);
  });
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

describe("LeeTKOB workspace", () => {
  it("selects a demo account before showing the authorized lab list and TA controls", async () => {
    const fetchMock = mockApi("ta");
    render(<Home />);
    expect(
      screen.queryByRole("heading", { name: "Labs" }),
    ).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: /Teaching assistant/ }));
    fireEvent.click(
      screen.getByRole("button", { name: "Continue as demo account" }),
    );
    expect(
      await screen.findByRole("heading", { name: "Labs" }),
    ).toBeInTheDocument();
    expect(fetchMock.mock.calls[0][0]).toBe("/judge-api/workspace");
    expect(
      screen.getByRole("button", { name: "Create lab" }),
    ).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Open Merge sort" }));
    expect(
      await screen.findByRole("heading", { name: "Merge sort" }),
    ).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Review queue" }));
    expect(
      await screen.findByText("No constraint verdicts in the queue."),
    ).toBeInTheDocument();
    expect(
      await screen.findByRole("button", { name: "Publish lab" }),
    ).toBeInTheDocument();
  });

  it("shows published deduction details and the appeal form to a student without TA controls", async () => {
    const published = {
      ...submission,
      deductionApplied: 3,
      deductions: [
        {
          verdictId: "v-1",
          constraintText: "Use merge sort",
          amount: 3,
          reason: "Reviewed by TA",
          canAppeal: true,
          evidence: [{ line: 4, text: "sort(a);" }],
        },
      ],
    };
    mockApi("student", published);
    render(<Home />);
    fireEvent.click(
      screen.getByRole("button", { name: "Continue as demo account" }),
    );
    fireEvent.click(
      await screen.findByRole("button", { name: "Open Merge sort" }),
    );
    expect(
      await screen.findByRole("button", { name: "Submit solution" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Create lab" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Review queue" }),
    ).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Submissions" }));
    fireEvent.click(await screen.findByRole("button", { name: /answer.cpp/ }));
    expect(
      await screen.findByText("Published deduction: 3 points"),
    ).toBeInTheDocument();
    expect(screen.getByText("4: sort(a);")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Appeal this deduction" }),
    ).toBeInTheDocument();
  });

  it("shows the judge result without a deduction or appeal form before publication", async () => {
    mockApi("student");
    render(<Home />);
    fireEvent.click(
      screen.getByRole("button", { name: "Continue as demo account" }),
    );
    fireEvent.click(
      await screen.findByRole("button", { name: "Open Merge sort" }),
    );
    fireEvent.click(await screen.findByRole("button", { name: "Submissions" }));
    fireEvent.click(await screen.findByRole("button", { name: /answer.cpp/ }));
    expect(
      await screen.findByText("accepted", { selector: "[role=status]" }),
    ).toBeInTheDocument();
    expect(screen.queryByText(/Published deduction/)).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Appeal this deduction" }),
    ).not.toBeInTheDocument();
  });
  it("refreshes a queued result automatically until the worker reports it judged", async () => {
    const baseline = mockApi("student");
    const next = baseline.getMockImplementation()!;
    let statusReads = 0;
    baseline.mockImplementation(async (url: string) => {
      if (url === "/judge-api/submissions/sub-1" && statusReads++ === 0)
        return Response.json({ ...submission, result: "", status: "queued" });
      return next(url);
    });
    render(<Home />);
    fireEvent.click(
      screen.getByRole("button", { name: "Continue as demo account" }),
    );
    fireEvent.click(
      await screen.findByRole("button", { name: "Open Merge sort" }),
    );
    fireEvent.click(await screen.findByRole("button", { name: "Submissions" }));
    fireEvent.click(await screen.findByRole("button", { name: /answer.cpp/ }));
    expect(
      await screen.findByText("queued", { selector: "[role=status]" }),
    ).toBeInTheDocument();
    expect(
      await screen.findByText(
        "accepted",
        { selector: "[role=status]" },
        { timeout: 3500 },
      ),
    ).toBeInTheDocument();
    expect(statusReads).toBe(2);
  });
  it("lets a TA filter submissions by student and open the complete source", async () => {
    const baseline = mockApi("ta");
    const next = baseline.getMockImplementation()!;
    baseline.mockImplementation(async (url: string) => {
      if (url.endsWith("/staff-submissions"))
        return Response.json([
          { ...submission, studentId: "stu-001" },
          {
            ...submission,
            id: "sub-2",
            filename: "sorting.cpp",
            studentId: "stu-002",
          },
        ]);
      if (url.endsWith("/staff-submissions/sub-2"))
        return Response.json({
          ...submission,
          id: "sub-2",
          filename: "sorting.cpp",
          studentId: "stu-002",
          source: "int main() {\n  return 0;\n}",
        });
      return next(url);
    });
    render(<Home />);
    fireEvent.click(screen.getByRole("button", { name: /Teaching assistant/ }));
    fireEvent.click(
      screen.getByRole("button", { name: "Continue as demo account" }),
    );
    fireEvent.click(
      await screen.findByRole("button", { name: "Open Merge sort" }),
    );
    fireEvent.click(
      await screen.findByRole("button", { name: "Student submissions" }),
    );
    await screen.findByRole("button", { name: /answer.cpp/ });
    fireEvent.change(screen.getByLabelText("Filter submissions by student"), {
      target: { value: "stu-002" },
    });
    expect(
      screen.queryByRole("button", { name: /answer.cpp/ }),
    ).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: /sorting.cpp/ }));
    expect(await screen.findByLabelText("C++ source code")).toHaveTextContent(
      "return 0;",
    );
  });
});
