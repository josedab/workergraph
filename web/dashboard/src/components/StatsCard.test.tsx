import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { StatsCard } from "./StatsCard";

describe("StatsCard", () => {
  it("renders label and value", () => {
    render(<StatsCard label="Total Queues" value={42} />);
    expect(screen.getByText("Total Queues")).toBeInTheDocument();
    expect(screen.getByText("42")).toBeInTheDocument();
  });

  it("renders string value", () => {
    render(<StatsCard label="Status" value="OK" />);
    expect(screen.getByText("OK")).toBeInTheDocument();
  });

  it("renders hint when provided", () => {
    render(<StatsCard label="Backlog" value={100} hint="across all queues" />);
    expect(screen.getByText("across all queues")).toBeInTheDocument();
  });

  it("does not render hint when not provided", () => {
    const { container } = render(<StatsCard label="Backlog" value={100} />);
    const hints = container.querySelectorAll(".mt-2.text-sm.text-slate-400");
    expect(hints.length).toBe(0);
  });

  it("applies tone-specific gradient class", () => {
    const { container } = render(<StatsCard label="Errors" value={5} tone="danger" />);
    const card = container.firstElementChild;
    expect(card?.className).toContain("rose");
  });

  it("uses default tone when not specified", () => {
    const { container } = render(<StatsCard label="Count" value={0} />);
    const card = container.firstElementChild;
    expect(card?.className).toContain("slate");
  });
});
