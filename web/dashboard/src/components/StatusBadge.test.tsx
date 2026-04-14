import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { StatusBadge } from "./StatusBadge";

describe("StatusBadge", () => {
  it("renders the value as a label", () => {
    render(<StatusBadge value="healthy" />);
    expect(screen.getByText("healthy")).toBeInTheDocument();
  });

  it("normalizes underscored values to spaces", () => {
    render(<StatusBadge value="approval_required" />);
    expect(screen.getByText("approval required")).toBeInTheDocument();
  });

  it("renders 'unknown' when value is null", () => {
    render(<StatusBadge value={null} />);
    expect(screen.getByText("unknown")).toBeInTheDocument();
  });

  it("applies severity styles when variant is severity", () => {
    const { container } = render(<StatusBadge value="sev1" variant="severity" />);
    const badge = container.querySelector("span");
    expect(badge?.className).toContain("rose");
  });
});
