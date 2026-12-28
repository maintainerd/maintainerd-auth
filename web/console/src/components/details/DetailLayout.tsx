import type { ReactNode } from "react"
import { ArrowLeft } from "lucide-react"
import { Button, Card, CardContent, Skeleton } from "@maintainerd/maintainerd-ui"
import { DetailsContainer } from "@/components/container"
import { RecordUnavailable } from "./RecordUnavailable"

interface DetailLayoutProps {
  backLabel: string
  onBack: () => void
  isLoading?: boolean
  isError?: boolean
  /** The query error, so a 403 or a 5xx is not reported as "not found" (UIX-004). */
  error?: unknown
  notFoundTitle?: string
  notFoundDescription?: string
  /** Rendered only once the entity has loaded successfully. */
  children: ReactNode
}

/**
 * The shared detail-page shell: a back link plus the standard loading skeleton
 * and not-found states. `children` (header + content) renders only on success,
 * so it can safely assume the entity exists.
 */
export function DetailLayout({
  backLabel,
  onBack,
  isLoading,
  isError,
  error,
  notFoundTitle,
  notFoundDescription,
  children,
}: DetailLayoutProps) {
  return (
    <DetailsContainer>
      <div className="flex flex-col gap-4">
        <Button
          data-md-back-button
          variant="ghost"
          size="sm"
          onClick={onBack}
          className="-ml-2 w-fit gap-2 text-muted-foreground"
        >
          <ArrowLeft className="size-4" />
          {backLabel}
        </Button>

        {isLoading ? (
          <DetailSkeleton />
        ) : isError ? (
          <RecordUnavailable
            error={error}
            notFoundTitle={notFoundTitle}
            notFoundDescription={notFoundDescription}
            backLabel={backLabel}
            onBack={onBack}
          />
        ) : (
          children
        )}
      </div>
    </DetailsContainer>
  )
}

function DetailSkeleton() {
  return (
    <>
      <Card>
        <CardContent className="space-y-5">
          <div className="flex items-center gap-4">
            <Skeleton className="size-14 rounded-xl" />
            <div className="space-y-2">
              <Skeleton className="h-5 w-48" />
              <Skeleton className="h-4 w-28" />
            </div>
          </div>
          <div className="grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-3">
            {Array.from({ length: 6 }).map((_, i) => (
              <div key={i} className="space-y-2">
                <Skeleton className="h-3 w-20" />
                <Skeleton className="h-4 w-32" />
              </div>
            ))}
          </div>
        </CardContent>
      </Card>
      <Skeleton className="h-64 w-full rounded-xl" />
    </>
  )
}
