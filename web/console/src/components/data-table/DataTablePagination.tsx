import type { Table } from "@tanstack/react-table"
import { useTranslation } from "react-i18next"
import {
  Button,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@maintainerd/maintainerd-ui"
import { ChevronLeft, ChevronRight, ChevronsLeft, ChevronsRight } from "lucide-react"

interface DataTablePaginationProps<TData> {
  table: Table<TData>
  pageSizeOptions?: number[]
  rowCount?: number // Optional: for server-side pagination
  /** `rowCount` is a lower bound (the server stopped counting): show it as "10,000+". */
  totalIsEstimate?: boolean
}

export function DataTablePagination<TData>({
  table,
  pageSizeOptions = [10, 20, 30, 40, 50],
  rowCount,
  totalIsEstimate = false,
}: DataTablePaginationProps<TData>) {
  const { t } = useTranslation()
  // Use rowCount if provided (server-side pagination), otherwise use table's row count (client-side)
  const totalRows = rowCount ?? table.getFilteredRowModel().rows.length

  // Everything fits on one page: say how many there are, without buttons that do nothing (UIX-382).
  if (!totalIsEstimate && totalRows <= Math.min(...pageSizeOptions) && table.getState().pagination.pageIndex === 0) {
    return totalRows > 0
      ? <p className="px-1 text-sm text-muted-foreground">{t("components.dataTable.resultCount", { count: totalRows })}</p>
      : null
  }

  return (
    <div className="flex flex-col gap-4 px-2 sm:flex-row sm:items-center sm:justify-between">
      {/* Left side - Rows per page and results info */}
      <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:space-x-2">
        <div className="flex items-center space-x-2">
          <p className="text-sm font-medium">{t("components.dataTable.rowsPerPage")}</p>
          <Select
            value={`${table.getState().pagination.pageSize}`}
            onValueChange={(value: string) => {
              table.setPageSize(Number(value))
            }}
          >
            <SelectTrigger aria-label={t("components.dataTable.rowsPerPage")} className="w-[72px] bg-background text-sm">
              <SelectValue placeholder={table.getState().pagination.pageSize} />
            </SelectTrigger>
            <SelectContent side="top">
              {pageSizeOptions.map((pageSize) => (
                <SelectItem key={pageSize} value={`${pageSize}`}>
                  {pageSize}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <div className="text-sm text-muted-foreground">
          {totalRows > 0
            ? t(totalIsEstimate ? "components.dataTable.resultsRangeEstimate" : "components.dataTable.resultsRange", {
                start: table.getState().pagination.pageIndex * table.getState().pagination.pageSize + 1,
                end: Math.min(
                  (table.getState().pagination.pageIndex + 1) * table.getState().pagination.pageSize,
                  totalRows
                ),
                total: totalIsEstimate ? totalRows.toLocaleString("en-US") : totalRows,
              })
            : t("components.dataTable.noResultsShort")}
        </div>
      </div>

      {/* Right side - Navigation buttons */}
      <div className="flex items-center space-x-2">
        <Button
          variant="outline"
          size="icon"
          className="hidden lg:flex"
          onClick={() => table.setPageIndex(0)}
          disabled={!table.getCanPreviousPage()}
        >
          <span className="sr-only">{t("components.dataTable.firstPage")}</span>
          <ChevronsLeft />
        </Button>
        <Button
          variant="outline"
          size="icon"
          onClick={() => table.previousPage()}
          disabled={!table.getCanPreviousPage()}
        >
          <span className="sr-only">{t("components.dataTable.previousPage")}</span>
          <ChevronLeft />
        </Button>
        <Button
          variant="outline"
          size="icon"
          onClick={() => table.nextPage()}
          disabled={!table.getCanNextPage()}
        >
          <span className="sr-only">{t("components.dataTable.nextPage")}</span>
          <ChevronRight />
        </Button>
        <Button
          variant="outline"
          size="icon"
          className="hidden lg:flex"
          onClick={() => table.setPageIndex(table.getPageCount() - 1)}
          disabled={!table.getCanNextPage()}
        >
          <span className="sr-only">{t("components.dataTable.lastPage")}</span>
          <ChevronsRight />
        </Button>
      </div>
    </div>
  )
}

