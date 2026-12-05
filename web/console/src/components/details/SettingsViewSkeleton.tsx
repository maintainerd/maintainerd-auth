import { Card, CardContent } from "@/components/ui/card"
import { Skeleton } from "@/components/ui/skeleton"

/**
 * Loading state of a settings view card (security policies, message delivery):
 * a title and a grid of six attributes. One copy for every view (UIX-013).
 */
// shortcut: an app component; move to @maintainerd/maintainerd-ui skeleton-patterns with UIX-210.
export function SettingsViewSkeleton() {
  return (
    <Card aria-hidden="true">
      <CardContent className="space-y-4 pt-6">
        <Skeleton className="h-5 w-48" />
        <div className="grid gap-4 md:grid-cols-3">
          {Array.from({ length: 6 }).map((_, i) => (
            <Skeleton key={i} className="h-10 w-full" />
          ))}
        </div>
      </CardContent>
    </Card>
  )
}
