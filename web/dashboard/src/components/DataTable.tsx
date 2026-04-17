"use client";

import { ReactNode, useMemo, useState } from "react";

import { cn } from "@/lib/format";

export type DataTableColumn<T> = {
  key: string;
  header: string;
  accessor?: keyof T;
  render?: (row: T) => ReactNode;
  sortValue?: (row: T) => string | number | null | undefined;
  sortable?: boolean;
  className?: string;
};

type DataTableProps<T> = {
  columns: Array<DataTableColumn<T>>;
  data: T[];
  getRowKey?: (row: T, index: number) => string;
  defaultSort?: { key: string; direction?: "asc" | "desc" };
  emptyState?: ReactNode;
};

type SortState = { key: string; direction: "asc" | "desc" };

function compareValues(left: string | number | null | undefined, right: string | number | null | undefined) {
  if (left === right) {
    return 0;
  }

  if (left === null || left === undefined) {
    return 1;
  }

  if (right === null || right === undefined) {
    return -1;
  }

  if (typeof left === "number" && typeof right === "number") {
    return left - right;
  }

  return String(left).localeCompare(String(right), undefined, { numeric: true, sensitivity: "base" });
}

export function DataTable<T extends object>({
  columns,
  data,
  getRowKey,
  defaultSort,
  emptyState,
}: DataTableProps<T>) {
  const [sortState, setSortState] = useState<SortState | null>(
    defaultSort ? { key: defaultSort.key, direction: defaultSort.direction ?? "asc" } : null,
  );

  const sortedData = useMemo(() => {
    if (!sortState) {
      return data;
    }

    const column = columns.find((item) => item.key === sortState.key);
    if (!column) {
      return data;
    }

    return [...data].sort((left, right) => {
      const leftValue = column.sortValue
        ? column.sortValue(left)
        : column.accessor
          ? (left[column.accessor] as string | number | null | undefined)
          : undefined;
      const rightValue = column.sortValue
        ? column.sortValue(right)
        : column.accessor
          ? (right[column.accessor] as string | number | null | undefined)
          : undefined;
      const result = compareValues(leftValue, rightValue);
      return sortState.direction === "asc" ? result : -result;
    });
  }, [columns, data, sortState]);

  return (
    <div className="panel overflow-hidden" role="region" aria-label="Data table">
      <div className="overflow-x-auto">
        <table className="min-w-full divide-y divide-slate-800" role="table">
          <thead className="bg-slate-900/80">
            <tr>
              {columns.map((column) => {
                const active = sortState?.key === column.key;
                const sortable = column.sortable ?? Boolean(column.accessor || column.sortValue);

                return (
                  <th
                    key={column.key}
                    scope="col"
                    className="px-4 py-3 text-left text-xs font-semibold uppercase tracking-[0.2em] text-slate-400"
                  >
                    {sortable ? (
                      <button
                        type="button"
                        aria-label={`Sort by ${column.header}`}
                        onClick={() =>
                          setSortState((current) => {
                            if (current?.key === column.key) {
                              return { key: column.key, direction: current.direction === "asc" ? "desc" : "asc" };
                            }

                            return { key: column.key, direction: defaultSort?.direction ?? "asc" };
                          })
                        }
                        className="inline-flex items-center gap-1 text-left transition hover:text-slate-200"
                      >
                        <span>{column.header}</span>
                        <span className={cn("text-slate-600", active && "text-cyan-300")}>{active ? (sortState?.direction === "asc" ? "↑" : "↓") : "↕"}</span>
                      </button>
                    ) : (
                      column.header
                    )}
                  </th>
                );
              })}
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-800 bg-slate-900/40">
            {sortedData.length === 0 ? (
              <tr>
                <td colSpan={columns.length} className="px-4 py-10">
                  {emptyState ?? <p className="text-sm text-slate-400">No records found.</p>}
                </td>
              </tr>
            ) : (
              sortedData.map((row, index) => {
                const rowId = (row as { id?: string | number }).id;

                return (
                  <tr key={getRowKey ? getRowKey(row, index) : String(rowId ?? index)} className="transition hover:bg-slate-800/40">
                    {columns.map((column) => (
                      <td key={column.key} className={cn("px-4 py-4 align-top text-sm text-slate-200", column.className)}>
                        {column.render
                          ? column.render(row)
                          : column.accessor
                            ? String((row as Record<string, unknown>)[String(column.accessor)] ?? "—")
                            : "—"}
                      </td>
                    ))}
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>
    </div>
  );
}
