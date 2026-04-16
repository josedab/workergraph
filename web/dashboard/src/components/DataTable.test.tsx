import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { DataTable, DataTableColumn } from "./DataTable";

type Row = { id: string; name: string; count: number };

const columns: DataTableColumn<Row>[] = [
  { key: "name", header: "Name", accessor: "name" },
  { key: "count", header: "Count", accessor: "count" },
];

const data: Row[] = [
  { id: "1", name: "Alpha", count: 10 },
  { id: "2", name: "Beta", count: 5 },
  { id: "3", name: "Gamma", count: 20 },
];

describe("DataTable", () => {
  it("renders column headers", () => {
    render(<DataTable columns={columns} data={data} />);
    const thead = screen.getAllByRole("columnheader");
    expect(thead).toHaveLength(2);
  });

  it("renders all data rows", () => {
    const { container } = render(<DataTable columns={columns} data={data} />);
    const tbody = container.querySelector("tbody")!;
    const rows = within(tbody).getAllByRole("row");
    expect(rows).toHaveLength(3);
  });

  it("shows empty state when data is empty", () => {
    render(<DataTable columns={columns} data={[]} />);
    expect(screen.getByText("No records found.")).toBeInTheDocument();
  });

  it("shows custom empty state", () => {
    render(<DataTable columns={columns} data={[]} emptyState={<p>Nothing here</p>} />);
    expect(screen.getByText("Nothing here")).toBeInTheDocument();
  });

  it("renders custom cell via render function", () => {
    const cols: DataTableColumn<Row>[] = [
      { key: "label", header: "Label", render: (row) => <strong data-testid="custom">{row.name}</strong> },
    ];
    render(<DataTable columns={cols} data={[data[0]]} />);
    const el = screen.getByTestId("custom");
    expect(el.tagName).toBe("STRONG");
    expect(el.textContent).toBe("Alpha");
  });

  it("applies default sort", () => {
    const { container } = render(
      <DataTable columns={columns} data={data} defaultSort={{ key: "count", direction: "desc" }} />,
    );
    const tbody = container.querySelector("tbody")!;
    const cells = within(tbody).getAllByRole("row").map((r) => within(r).getAllByRole("cell")[1].textContent);
    expect(cells).toEqual(["20", "10", "5"]);
  });
});
