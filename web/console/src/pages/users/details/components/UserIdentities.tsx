import { useState } from "react"
import { useTranslation } from "react-i18next"
import { Key, Calendar, Globe, Unlink } from "lucide-react"
import { cn, ListSkeleton } from "@maintainerd/maintainerd-ui"
import { getProviderBrand } from "@/components/provider-config/providerBrand"
import { formatDateTime } from "@/lib/format"
import { InformationCard } from "@/components/card"
import { EmptyState } from "@/components/details"
import { DataTablePagination, RowActions, usePaginationTable, type RowActionItem } from "@/components/data-table"
import { useUserIdentities, useUnlinkUserIdentity } from "@/hooks/useUsers"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import type { UserIdentity } from "@/services/api/users/types"
import { type PaginationState } from "@tanstack/react-table"

interface UserIdentitiesProps {
  userId: string
}

const formatConnected = (value: string) => formatDateTime(value, "dateLong")

export function UserIdentities({ userId }: UserIdentitiesProps) {
  const { t } = useTranslation()
  const mayUpdate = useCan("user:update")
  const { showSuccess, showError } = useToast()
  const [pagination, setPagination] = useState<PaginationState>({
    pageIndex: 0,
    pageSize: 10,
  })

  const { data, isLoading, isError } = useUserIdentities(userId, {
    page: pagination.pageIndex + 1,
    limit: pagination.pageSize,
    sort_by: 'created_at',
    sort_order: 'desc',
  })

  const unlinkMutation = useUnlinkUserIdentity()

  const handleUnlink = async (identityId: string) => {
    try {
      await unlinkMutation.mutateAsync({ userId, identityId })
      showSuccess(t("users.identities.unlinked"))
    } catch (error) {
      showError(error)
    }
  }

  const table = usePaginationTable({
    pagination,
    onPaginationChange: setPagination,
    pageCount: data?.total_pages ?? 0,
  })

  // Never strand a user: only offer unlink when they have more than one identity.
  const canUnlink = mayUpdate && (data?.total ?? 0) > 1

  const identityActions = (identity: UserIdentity): RowActionItem[] =>
    canUnlink
      ? [
          {
            key: "unlink",
            label: t("users.identities.unlink"),
            icon: Unlink,
            destructive: true,
            onSelect: () => handleUnlink(identity.user_identity_id),
            confirm: {
              title: t("users.identities.unlink"),
              description: t("users.identities.unlinkDescription"),
              confirmText: t("users.identities.unlinkConfirm"),
            },
          },
        ]
      : []

  return (
    <InformationCard
      title={t("users.identities.title")}
      description={t("users.identities.description")}
      icon={Key}
    >
      <div className="space-y-4">
        {isLoading && <ListSkeleton label={t("components.loadingScreen.loading")} />}

        {isError && (
          <p className="py-8 text-center text-sm text-destructive">{t("users.identities.loadFailed")}</p>
        )}

        {data && data.rows.length === 0 && (
          <EmptyState
            icon={Key}
            title={t("users.identities.emptyTitle")}
            description={t("users.identities.emptyDescription")}
          />
        )}

        {data && data.rows.length > 0 && (
          <div className="space-y-3">
            {data.rows.map((identity: UserIdentity) => {
              const actions = identityActions(identity)
              // Show the actual provider's brand mark rather than a generic key.
              const { Icon: ProviderIcon, color: providerColor } = getProviderBrand(identity.provider)
              return (
                <div data-md-listing-item key={identity.user_identity_id} className="rounded-lg border p-4">
                  <div className="flex items-start justify-between gap-3">
                    <div className="flex min-w-0 flex-1 items-start gap-3">
                      <div data-md-listing-icon className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
                        <ProviderIcon className={cn("size-4", providerColor)} />
                      </div>
                      <div className="min-w-0 flex-1 space-y-3">
                        {/* Provider + subject */}
                        <div className="grid gap-3 sm:grid-cols-2">
                          <div className="space-y-0.5">
                            <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
                              {t("users.identities.provider")}
                            </p>
                            <p className="text-sm font-medium capitalize">{identity.provider}</p>
                          </div>
                          <div className="min-w-0 space-y-0.5">
                            <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
                              {t("users.identities.subject")}
                            </p>
                            <p className="break-all font-mono text-sm">{identity.sub}</p>
                          </div>
                        </div>

                        {/* Issuing identity provider — not a client. Which
                            applications can use this identity is configured on
                            the provider's connections, not stored here. */}
                        {identity.identity_provider_name && (
                          <div data-md-listing-nested className="space-y-2 rounded-md border bg-muted/30 p-3">
                            <div className="flex items-center gap-1.5 text-xs font-medium uppercase tracking-wide text-muted-foreground">
                              <Globe className="size-3.5" />
                              {t("users.identities.identityProvider")}
                            </div>
                            <div className="flex flex-wrap items-center gap-2">
                              <span className="text-sm font-medium">{identity.identity_provider_name}</span>
                            </div>
                          </div>
                        )}

                        {/* Footer */}
                        <div data-md-listing-meta className="flex items-center gap-1 text-xs text-muted-foreground">
                          <Calendar className="size-3" />
                          {t("users.identities.connected", { date: formatConnected(identity.created_at) })}
                        </div>
                      </div>
                    </div>
                    {actions.length > 0 && <RowActions items={actions} />}
                  </div>
                </div>
              )
            })}
          </div>
        )}

        {/* Pagination controls */}
        {data && data.total > 0 && (
          <div className="pt-4 border-t">
            <DataTablePagination table={table} rowCount={data.total} />
          </div>
        )}
      </div>
    </InformationCard>
  )
}
