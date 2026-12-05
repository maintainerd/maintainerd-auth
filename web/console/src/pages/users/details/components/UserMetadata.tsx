import { Braces } from "lucide-react"
import { useTranslation } from "react-i18next"
import { InformationCard } from "@/components/card"
import { EmptyState } from "@/components/details"
import { EMPTY_VALUE } from "@/lib/format"
import type { User } from "@/services/api/users/types"

interface UserMetadataProps {
  user: User
}

function formatValue(value: unknown): string {
  if (value === null || value === undefined) return EMPTY_VALUE
  if (typeof value === "boolean") return value ? "true" : "false"
  if (Array.isArray(value)) return value.join(", ")
  if (typeof value === "object") return JSON.stringify(value)
  return String(value)
}

export function UserMetadata({ user }: UserMetadataProps) {
  const { t } = useTranslation()
  const metadata = user.metadata || {}
  const entries = Object.entries(metadata)

  return (
    <InformationCard
      title={t("users.metadata.title")}
      description={t("users.metadata.description")}
      icon={Braces}
    >
      {entries.length === 0 ? (
        <EmptyState
          icon={Braces}
          title={t("users.metadata.emptyTitle")}
          description={t("users.metadata.emptyDescription")}
        />
      ) : (
        <div data-md-listing-nested className="divide-y rounded-lg border">
          {entries.map(([key, value]) => (
            <div
              key={key}
              className="grid grid-cols-1 gap-1 px-4 py-3 sm:grid-cols-[minmax(0,14rem)_1fr] sm:gap-4"
            >
              <div className="text-sm font-medium break-all">{key}</div>
              <div className="font-mono text-sm text-muted-foreground break-all">{formatValue(value)}</div>
            </div>
          ))}
        </div>
      )}
    </InformationCard>
  )
}
