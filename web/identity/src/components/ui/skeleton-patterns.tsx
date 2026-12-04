import { cn } from "@/lib/utils"
import { Skeleton } from "./skeleton"

/*
 * Loading tier 3, section (DESIGN-SYSTEM.md 5): skeletons that mirror the
 * final layout. A section never shows a spinner and never a blank card.
 */

const rows = (n: number) => Array.from({ length: n }, (_, i) => i)

/** A table: a header bar plus rows at the real row height. */
function TableSkeleton({ rows: count = 5, columns = 4, className }: { rows?: number; columns?: number; className?: string }) {
  return (
    <div data-slot="table-skeleton" aria-hidden="true" className={cn("overflow-hidden rounded-sm border", className)}>
      <div className="flex h-10 items-center gap-4 border-b border-border-strong bg-background px-2">
        {rows(columns).map((c) => (
          <Skeleton key={c} className="h-3 flex-1" />
        ))}
      </div>
      {rows(count).map((r) => (
        <div key={r} className="flex h-12 items-center gap-4 border-b px-2 last:border-b-0">
          {rows(columns).map((c) => (
            <Skeleton key={c} className="h-4 flex-1" />
          ))}
        </div>
      ))}
    </div>
  )
}

/** A list of icon-and-two-line items, as in a detail tab. */
function ListSkeleton({
  rows: count = 3,
  className,
  label = "Loading",
}: {
  rows?: number
  className?: string
  /** What is loading, for screen readers: the rows themselves are hidden (UIX-111). */
  label?: string
}) {
  return (
    <div data-slot="list-skeleton" role="status" className={cn("space-y-3", className)}>
      <span className="sr-only">{label}</span>
      {rows(count).map((r) => (
        <div key={r} aria-hidden="true" className="flex items-center gap-3 rounded-sm border p-4">
          <Skeleton className="size-9 shrink-0" />
          <div className="flex-1 space-y-2">
            <Skeleton className="h-4 w-40" />
            <Skeleton className="h-3 w-56" />
          </div>
        </div>
      ))}
    </div>
  )
}

/** A form: a label and a control per field. */
function FormSkeleton({ fields = 3, className }: { fields?: number; className?: string }) {
  return (
    <div data-slot="form-skeleton" aria-hidden="true" className={cn("space-y-5", className)}>
      {rows(fields).map((f) => (
        <div key={f} className="space-y-2">
          <Skeleton className="h-4 w-28" />
          <Skeleton className="h-10 w-full" />
        </div>
      ))}
    </div>
  )
}

/** A detail page header: icon, title and one meta line. */
function DetailHeaderSkeleton({ className }: { className?: string }) {
  return (
    <div data-slot="detail-header-skeleton" aria-hidden="true" className={cn("flex items-center gap-4", className)}>
      <Skeleton className="size-14 shrink-0" />
      <div className="flex-1 space-y-2">
        <Skeleton className="h-6 w-56" />
        <Skeleton className="h-4 w-80 max-w-full" />
      </div>
    </div>
  )
}

export { TableSkeleton, ListSkeleton, FormSkeleton, DetailHeaderSkeleton }
