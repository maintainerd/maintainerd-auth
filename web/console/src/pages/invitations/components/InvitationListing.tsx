import { useMemo } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { useCanAccess } from "@/hooks/useAccess"
import type { SortingState } from "@tanstack/react-table"
import { ResourceListing, type FilterGroup } from "@/components/data-table"
import { useInvitesList } from "@/hooks/useInvites"
import { inviteColumns } from "./InviteColumns"

const DEFAULT_SORT: SortingState = [{ id: "Invited", desc: true }]
const SEARCH_FIELDS = ["invited_email"]
const STATUS_OPTIONS = ["pending", "accepted", "expired", "revoked"]

export function InvitationListing({ tableInCard }: { tableInCard?: boolean } = {}) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const canAccess = useCanAccess()
  const filterGroups = useMemo<readonly FilterGroup[]>(() => [
    { key: "status", label: t("invitations.listing.filters.status"), options: STATUS_OPTIONS },
  ], [t])

  return (
    <ResourceListing
      tableInCard={tableInCard}
      columns={inviteColumns}
      defaultSort={DEFAULT_SORT}
      searchFields={SEARCH_FIELDS}
      searchPlaceholder={t("invitations.listing.searchPlaceholder")}
      useData={useInvitesList}
      filterGroups={filterGroups}
      onRowClick={(invite) => navigate(`/invites/${invite.invite_id}`)}
      onCreate={canAccess("/invites/create") ? () => navigate(`/invites/create`) : undefined}
      createLabel={t("invitations.listing.createLabel")}
      emptyTitle={t("invitations.listing.emptyTitle")}
      emptyDescription={t("invitations.listing.emptyDescription")}
    />
  )
}
