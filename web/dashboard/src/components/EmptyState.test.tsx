import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { EmptyState } from "./EmptyState";

describe("EmptyState", () => {
  it("renders title and description", () => {
    render(<EmptyState title="No queues" description="Create a queue to get started." />);
    expect(screen.getByText("No queues")).toBeInTheDocument();
    expect(screen.getByText("Create a queue to get started.")).toBeInTheDocument();
  });

  it("renders with a dashed border container", () => {
    const { container } = render(<EmptyState title="Empty" description="Nothing to show" />);
    const wrapper = container.firstElementChild;
    expect(wrapper?.className).toContain("border-dashed");
  });
});
