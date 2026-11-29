import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import Home from "./page";

describe("PA#3 workspace", () => {
  it("offers lab creation for a TA and hides it when switching to a student", () => {
    render(<Home />);
    expect(
      screen.getByRole("heading", { name: "LeeTKOB" }),
    ).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText("Demo account"), {
      target: { value: "ta-class-a" },
    });
    expect(
      screen.getByRole("heading", { name: "Create a lab" }),
    ).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText("Demo account"), {
      target: { value: "student-1" },
    });
    expect(
      screen.queryByRole("heading", { name: "Create a lab" }),
    ).not.toBeInTheDocument();
    expect(
      screen.getByRole("heading", { name: "Open a lab" }),
    ).toBeInTheDocument();
  });
});
