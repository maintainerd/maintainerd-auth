import type { ReactNode } from "react"
import { ArrowLeft, AlertCircle } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Button } from "@/components/ui/button"
import { Card, CardContent } from "@/components/ui/card"
import { Skeleton } from "@/components/ui/skeleton"
import { StatusMessage } from "@/components/feedback/StatusMessage"
import { DetailsContainer } from "@/components/container"
import { errorKind } from "@/services/api/errors"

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
  const { t } = useTranslation()
  const kind = error ? errorKind(error) : "not-found"
  const errorCopy =
    kind === "forbidden"
      ? { title: t("components.detailLayout.forbiddenTitle"), description: t("components.detailLayout.forbiddenDescription") }
      : kind === "unavailable" || kind === "rate-limited" || kind === "unknown"
        ? { title: t("components.detailLayout.unavailableTitle"), description: t("components.detailLayout.unavailableDescription") }
        : {
            title: notFoundTitle ?? t("components.detailLayout.notFoundTitle"),
            description: notFoundDescription ?? t("components.detailLayout.notFoundDescription"),
          }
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
          <DetailError
            title={errorCopy.title}
            description={errorCopy.description}
            backLabel={backLabel}
            onBack={onBack}
            onRetry={kind === "unavailable" || kind === "rate-limited" || kind === "unknown" ? () => window.location.reload() : undefined}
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

function DetailError({
  title,
  description,
  backLabel,
  onBack,
  onRetry,
}: {
  title: string
  description: string
  backLabel: string
  onBack: () => void
  onRetry?: () => void
}) {
  const { t } = useTranslation()
  return (
    <StatusMessage variant="shell" icon={AlertCircle} title={title} description={description}>
      <Button data-md-back-button variant="outline" onClick={onBack}>
        <ArrowLeft className="mr-2 size-4" />
        {backLabel}
      </Button>
      {onRetry && <Button onClick={onRetry}>{t("common.actions.tryAgain")}</Button>}
    </StatusMessage>
  )
}
