import type { ReactNode } from "react"
import type { Table as TableType } from "@tanstack/react-table"
import { flexRender } from "@tanstack/react-table"
import { useTranslation } from "react-i18next"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  Skeleton,
  cn,
} from "@maintainerd/maintainerd-ui"

interface DataTableProps<TData> {
  table: TableType<TData>
  columnCount: number
  emptyMessage?: string
  /** Rich empty state rendered in the no-rows cell; falls back to `emptyMessage`. */
  emptyState?: ReactNode
  isLoading?: boolean
  error?: Error | null
  /** When provided, rows are clickable (except clicks on interactive controls). */
  onRowClick?: (row: TData) => void
}

/** Text cut short by its column shows in full on hover (UIX-341). */
function nameCutText(event: React.MouseEvent) {
  const el = event.target as HTMLElement
  if (!el.title && el.childElementCount === 0 && el.scrollWidth > el.clientWidth + 1 && !el.classList.contains("sr-only")) el.title = el.textContent ?? ""
}

export function DataTable<TData>({
  table,
  columnCount,
  emptyMessage,
  emptyState,
  isLoading = false,
  error = null,
  onRowClick,
}: DataTableProps<TData>) {
  const { t } = useTranslation()
  return (
    <Table
      // Mobile: the table parts are plain blocks, or the browser wraps the cards in
      // a table of its own that is as narrow, or as wide, as their text (UIX-342).
      className="block border-b border-border text-sm md:table [&_tr]:border-border max-md:[&_tbody]:block max-md:[&_td]:block max-md:[&_tr]:block"
      onMouseOver={nameCutText}>
      <colgroup>
        {table.getAllLeafColumns().map((col) => (
          <col key={col.id} style={col.id === "actions" ? { width: 56 } : undefined} />
        ))}
      </colgroup>
      {/* On mobile the header is hidden and each row stacks into one column;
          the normal table layout returns at md+. The header uses the shared
          neutral muted surface so tables match the surrounding chrome. */}
      <TableHeader className="hidden md:table-header-group [&_tr]:border-b [&_tr]:bg-muted [&_tr]:hover:bg-muted">
          {table.getHeaderGroups().map((headerGroup) => (
            <TableRow key={headerGroup.id}>
              {headerGroup.headers.map((header) => {
                const isActionsHeader = header.column.id === "actions"
                return (
                  <TableHead key={header.id} className={cn("h-9 text-xs", isActionsHeader && "w-14 text-right")}>
                    {header.isPlaceholder
                      ? null
                      : isActionsHeader
                        ? <span className="sr-only">{t("components.dataTable.actions")}</span>
                        : flexRender(
                          header.column.columnDef.header,
                          header.getContext()
                        )}
                  </TableHead>
                )
              })}
            </TableRow>
          ))}
        </TableHeader>
        <TableBody>
          {isLoading ? (
            Array.from({ length: 5 }).map((_, rowIndex) => (
              <TableRow key={`skeleton-${rowIndex}`}>
                {Array.from({ length: columnCount }).map((_, cellIndex) => (
                  <TableCell key={cellIndex}>
                    <Skeleton className="h-5 w-full max-w-[180px]" />
                  </TableCell>
                ))}
              </TableRow>
            ))
          ) : error ? (
            <TableRow>
              <TableCell
                colSpan={columnCount}
                className="min-h-24 text-center md:h-24"
              >
                <p className="text-destructive">{t("components.dataTable.loadFailed")}</p>
              </TableCell>
            </TableRow>
          ) : table.getRowModel().rows?.length ? (
            table.getRowModel().rows.map((row) => (
              <TableRow
                key={row.id}
                data-state={row.getIsSelected() && "selected"}
                // Mobile: a padded card (relative, so the actions can pin to the
                // top-right). md+: a normal table row.
                className={cn(
                  "relative block p-4 pr-14 md:static md:table-row md:p-0 md:pr-0",
                  onRowClick && "cursor-pointer",
                )}
                // Stays a table row (no role="button"): a button may not hold the
                // row's own menu trigger, and cells must keep their table
                // semantics (UIX-017). Focus + Enter/Space still open it.
                tabIndex={onRowClick ? 0 : undefined}
                onClick={
                  onRowClick
                    ? (event) => {
                        const target = event.target as HTMLElement
                        // Portaled UI (the row-actions menu, confirm dialogs) lives
                        // outside the row in the DOM but bubbles here via React's
                        // tree — ignore those so they don't trigger navigation.
                        if (!event.currentTarget.contains(target)) return
                        // Ignore in-row interactive controls (e.g. the menu trigger).
                        if (target.closest("button, a, input, label")) return
                        onRowClick(row.original)
                      }
                    : undefined
                }
                onKeyDown={
                  onRowClick
                    ? (event) => {
                        // Only the row itself activates via keyboard; inner controls
                        // (menu trigger, etc.) handle their own keys.
                        if (event.target !== event.currentTarget) return
                        if (event.key === "Enter" || event.key === " ") {
                          event.preventDefault()
                          onRowClick(row.original)
                        }
                      }
                    : undefined
                }
              >
                {row.getVisibleCells().map((cell) => {
                  const isActions = cell.column.id === "actions"
                  return (
                    <TableCell
                      key={cell.id}
                      className={cn(
                        "md:table-cell md:px-3 md:py-3",
                        isActions
                          ? // Mobile: pinned to the card's top-right, level with the name.
                            "absolute right-3 top-3 p-0 md:static md:w-14 md:pl-0 md:text-right"
                          : // Mobile: stacked, compact, card padding handles the gutters.
                            "block px-0 py-1",
                      )}
                    >
                      {flexRender(cell.column.columnDef.cell, cell.getContext())}
                    </TableCell>
                  )
                })}
              </TableRow>
            ))
          ) : (
            <TableRow className="hover:bg-transparent">
              <TableCell
                colSpan={columnCount}
                className="min-h-24 text-center md:h-24"
              >
                {emptyState ?? emptyMessage ?? t("components.dataTable.noResults")}
              </TableCell>
            </TableRow>
          )}
        </TableBody>
      </Table>
  )
}
