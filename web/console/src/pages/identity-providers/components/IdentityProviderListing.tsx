import { useNavigate } from "react-router-dom"
import { useCanAccess } from "@/hooks/useAccess"
import type { SortingState } from "@tanstack/react-table"
import { ResourceListing, type FilterGroup } from "@/components/data-table"
import { identityProviderColumns } from "./IdentityProviderColumns"
import { useIdentityProvidersList } from "@/hooks/useIdentityProviders"
import { useMemo } from "react"
import { useTranslation } from "react-i18next"

const DEFAULT_SORT: SortingState = [{ id: "name", desc: false }]
const SEARCH_FIELDS = ["search"]
const STATUS_OPTIONS = ["active", "inactive"] as const
const TYPE_OPTIONS = ["system", "enterprise", "social"] as const
const PROVIDER_OPTIONS = ["maintainerd", "saml", "cognito", "auth0", "google", "facebook", "github", "gitlab", "microsoft", "linkedin", "twitter"] as const

export function IdentityProviderListing({ tableInCard }: { tableInCard?: boolean } = {}) {
  const navigate = useNavigate()
  const canAccess = useCanAccess()
  const { t } = useTranslation()
  const filterGroups = useMemo<readonly FilterGroup[]>(
    () => [
      { key: "status", label: t("identityProviders.listing.statusFilter"), options: STATUS_OPTIONS },
      { key: "provider_type", label: t("identityProviders.listing.typeFilter"), options: TYPE_OPTIONS },
      { key: "provider", label: t("identityProviders.listing.providerFilter"), options: PROVIDER_OPTIONS },
    ],
    [t],
  )

  return (
    <ResourceListing
      tableInCard={tableInCard}
      columns={identityProviderColumns}
      defaultSort={DEFAULT_SORT}
      searchFields={SEARCH_FIELDS}
      searchPlaceholder={t("identityProviders.listing.searchPlaceholder")}
      useData={useIdentityProvidersList}
      filterGroups={filterGroups}
      onRowClick={(provider) => navigate(`/providers/identity/${provider.identity_provider_id}`)}
      onCreate={canAccess("/providers/identity/create") ? () => navigate(`/providers/identity/create`) : undefined}
      createLabel={t("identityProviders.listing.create")}
      emptyTitle={t("identityProviders.listing.emptyTitle")}
      emptyDescription={t("identityProviders.listing.emptyDescription")}
    />
  )
}
