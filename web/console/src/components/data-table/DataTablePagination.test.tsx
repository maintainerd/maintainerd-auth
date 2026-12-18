import { describe, it, expect } from "vitest"
import { render, screen } from "@testing-library/react"
import { useState } from "react"
import { usePaginationTable } from "./usePaginationTable"
import { DataTablePagination } from "./DataTablePagination"

function Harness({ rowCount, totalIsEstimate }: { rowCount: number; totalIsEstimate?: boolean }) {
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 10 })
  const table = usePaginationTable({
    pagination,
    onPaginationChange: (updater) => setPagination((prev) => (typeof updater === "function" ? updater(prev) : updater)),
    pageCount: Math.ceil(rowCount / 10),
  })
  return <DataTablePagination table={table} rowCount={rowCount} totalIsEstimate={totalIsEstimate} />
}

describe("DataTablePagination total", () => {
  it("shows an exact total as a plain number (DAT-024)", () => {
    render(<Harness rowCount={1234} />)
    expect(screen.getByText("1-10 of 1234 results")).toBeInTheDocument()
  })

  it('shows an estimated total as "10,000+" (DAT-024)', () => {
    render(<Harness rowCount={10000} totalIsEstimate />)
    expect(screen.getByText("1-10 of 10,000+ results")).toBeInTheDocument()
    // The pager still pages: more than one page exists.
    expect(screen.getByRole("button", { name: /go to next page/i })).toBeEnabled()
  })

  it("shows no total when there are no rows, estimate or not", () => {
    render(<Harness rowCount={0} totalIsEstimate />)
    expect(screen.getByText("No results")).toBeInTheDocument()
  })
})
