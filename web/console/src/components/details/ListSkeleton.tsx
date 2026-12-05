import type { ComponentProps } from "react"
import { useTranslation } from "react-i18next"
import { ListSkeleton as SkeletonRows } from "@/components/ui/skeleton-patterns"

/**
 * The one list loading state (UIX-111): the shared skeleton rows, announced as
 * a status saying what is loading (the rows themselves are hidden from screen
 * readers).
 */
export function ListSkeleton({ label, ...rows }: ComponentProps<typeof SkeletonRows> & { label?: string }) {
  const { t } = useTranslation()
  return (
    <div role="status">
      <span className="sr-only">{label ?? t("components.loadingScreen.loading")}</span>
      <SkeletonRows {...rows} />
    </div>
  )
}
