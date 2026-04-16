import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

vi.mock("next/navigation", () => ({
  usePathname: () => "/queues",
}));

vi.mock("next/link", () => ({
  default: ({ href, children, className }: { href: string; children: React.ReactNode; className?: string }) => (
    <a href={href} className={className}>{children}</a>
  ),
}));

import { Sidebar } from "./Sidebar";

describe("Sidebar", () => {
  it("renders all navigation items", () => {
    render(<Sidebar />);
    expect(screen.getByText("Dashboard")).toBeInTheDocument();
    expect(screen.getByText("Queues")).toBeInTheDocument();
    expect(screen.getByText("Workers")).toBeInTheDocument();
    expect(screen.getByText("Incidents")).toBeInTheDocument();
    expect(screen.getByText("Policies")).toBeInTheDocument();
  });

  it("renders the WorkerGraph branding", () => {
    render(<Sidebar />);
    expect(screen.getAllByText("WorkerGraph").length).toBeGreaterThanOrEqual(1);
    expect(screen.getAllByText("Ops Dashboard").length).toBeGreaterThanOrEqual(1);
    expect(screen.getAllByText("WG").length).toBeGreaterThanOrEqual(1);
  });

  it("renders navigation links with correct hrefs", () => {
    render(<Sidebar />);
    const links = screen.getAllByRole("link");
    const hrefs = links.map((link) => link.getAttribute("href"));
    expect(hrefs).toContain("/");
    expect(hrefs).toContain("/queues");
    expect(hrefs).toContain("/workers");
    expect(hrefs).toContain("/incidents");
    expect(hrefs).toContain("/policies");
  });

  it("highlights the active route", () => {
    render(<Sidebar />);
    const links = screen.getAllByRole("link");
    const queuesLink = links.find((link) => link.getAttribute("href") === "/queues");
    expect(queuesLink?.className).toContain("cyan");
  });
});
