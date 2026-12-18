import { useCallback } from "react"
import { useTranslation } from "react-i18next"

// Canonical status pill for the whole app. Common status keywords → dot colour;
// any entity's status string maps through here and unknown values fall back to a
// neutral dot. Colour is carried by a small dot (not a pastel block), which
// reads enterprise rather than "vibecoded". This is the single StatusBadge — the
// pastel/icon variant was retired so every listing, header, and tab matches.
export const STATUS_DOT = {
  active: "bg-success",
  enabled: "bg-success",
  verified: "bg-success",
  accepted: "bg-success",
  allow: "bg-success",
  pending: "bg-warning",
  draft: "bg-warning",
  configuring: "bg-warning",
  maintenance: "bg-warning",
  inactive: "bg-muted-foreground",
  disabled: "bg-muted-foreground",
  archived: "bg-muted-foreground",
  expired: "bg-muted-foreground",
  deny: "bg-destructive",
  suspended: "bg-destructive",
  blocked: "bg-destructive",
  revoked: "bg-destructive",
  quarantined: "bg-destructive",
  deprecated: "bg-destructive",
} satisfies Record<string, string>

type KnownStatus = keyof typeof STATUS_DOT

export const isKnownStatus = (status: string): status is KnownStatus => Object.hasOwn(STATUS_DOT, status)

/** Catalog text for a status keyword (UIX-218); an unknown keyword stays as the API sent it. */
export function useStatusLabel(): (status: string) => string {
  const { t } = useTranslation()
  // Stable identity: callers list it in memo deps (the filter groups), and a new
  // function every render would rebuild them and re-run the table's URL sync.
  return useCallback(
    (status) => {
      const key = status?.toLowerCase() ?? ""
      return isKnownStatus(key) ? t(`common.statuses.${key}`) : status
    },
    [t],
  )
}
