import type { ComponentProps } from "react"
import { ListSkeleton as SkeletonRows } from "@/components/ui/skeleton-patterns"

/**
 * The one list loading state (UIX-111): the shared skeleton rows, announced as
 * a status saying what is loading (the rows themselves are hidden from screen
 * readers).
 */
export function ListSkeleton({ label = "Loading", ...rows }: ComponentProps<typeof SkeletonRows> & { label?: string }) {
  return (
    <div role="status">
      <span className="sr-only">{label}</span>
      <SkeletonRows {...rows} />
    </div>
  )
}
