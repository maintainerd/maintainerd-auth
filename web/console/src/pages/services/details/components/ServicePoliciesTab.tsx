import { useState } from "react"
import { Link, useNavigate } from "react-router-dom"
import { FileText, Plus, Eye, Trash2 } from "lucide-react"
import { Button, ListSkeleton } from "@maintainerd/maintainerd-ui"
import { InformationCard } from "@/components/card"
import { EmptyState } from "@/components/details"
import { SystemBadge } from "@/components/badges"
import { DataTablePagination, usePaginationTable, RowActions, type RowActionItem } from "@/components/data-table"
import { PolicyAssignDialog } from "./PolicyAssignDialog"
import { useServicePolicies } from "../hooks/useServicePolicies"
import { useServicePolicyMutations } from "../hooks/useServicePolicyMutations"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import { type PaginationState } from "@tanstack/react-table"
import type { Policy } from "@/services/api/policies/types"
import { useTranslation } from "react-i18next"

interface ServicePoliciesTabProps {
  serviceId: string
}

export function ServicePoliciesTab({ serviceId }: ServicePoliciesTabProps) {
  const navigate = useNavigate()
  const { t } = useTranslation()
  const [pagination, setPagination] = useState<PaginationState>({
    pageIndex: 0,
    pageSize: 10,
  })
  const [isDialogOpen, setIsDialogOpen] = useState(false)

  const { data, isLoading, isError } = useServicePolicies({
    serviceId,
    limit: pagination.pageSize,
    page: pagination.pageIndex + 1,
    sortBy: "name",
    sortOrder: "asc",
  })

  const table = usePaginationTable({
    pagination,
    onPaginationChange: setPagination,
    pageCount: data?.total_pages ?? 0,
  })

  const { removePolicy: removePolicyMutation } = useServicePolicyMutations(serviceId)
  const { showSuccess, showError } = useToast()
  // Only what the caller's role can do is offered; the server refuses the rest (UIX-321).
  const mayAssign = useCan("service:policy:assign")
  const mayRemove = useCan("service:policy:remove")

  const removePolicy = async (policy: Policy) => {
    try {
      await removePolicyMutation.mutateAsync(policy.policy_id)
      showSuccess(t("services.policiesTab.removed", { name: policy.name }))
    } catch (error) {
      showError(error)
    }
  }

  const navState = { from: `/services/${serviceId}`, backLabel: t("services.header.backToDetails") }
  const existingPolicyIds = data?.rows.map((p) => p.policy_id) ?? []

  const policyActions = (policy: Policy): RowActionItem[] => {
    const items: RowActionItem[] = [
      {
        key: "view",
        label: t("services.actions.view"),
        icon: Eye,
        onSelect: () => navigate(`/policies/${policy.policy_id}`, { state: navState }),
      },
    ]

    if (mayRemove) {
      items.push({
        key: "remove",
        label: t("services.policiesTab.remove"),
        icon: Trash2,
        destructive: true,
        separatorBefore: true,
        onSelect: () => removePolicy(policy),
        confirm: {
          title: t("services.policiesTab.removeTitle"),
          description: t("services.policiesTab.removeDescription"),
          confirmText: t("common.actions.remove"),
        },
      })
    }

    return items
  }

  return (
    <>
      <InformationCard
        title={t("services.policiesTab.title")}
        description={t("services.policiesTab.description")}
        icon={FileText}
        action={
          mayAssign ? (
            <Button size="sm" className="gap-2" onClick={() => setIsDialogOpen(true)}>
              <Plus className="h-4 w-4" />
              {t("services.policiesTab.add")}
            </Button>
          ) : undefined
        }
      >
        <div className="space-y-4">
          {isLoading && <ListSkeleton label={t("components.loadingScreen.loading")} />}

          {isError && (
            <p className="py-8 text-center text-sm text-destructive">{t("services.policiesTab.loadError")}</p>
          )}

          {data && data.rows.length === 0 && (
            <EmptyState
              icon={FileText}
              title={t("services.policiesTab.emptyTitle")}
              description={t("services.policiesTab.emptyDescription")}
            />
          )}

          {data && data.rows.length > 0 && (
            <div className="space-y-3">
              {data.rows.map((policy) => (
                <div
                  key={policy.policy_id}
                  // The name link covers the whole row (stretched link), so the row is
                  // one link and the menu is a sibling control, never nested (UIX-323).
                  data-md-listing-item
                  className="relative flex items-start justify-between gap-3 rounded-lg border p-4 transition-colors hover:bg-accent/50"
                >
                  <div className="flex min-w-0 items-start gap-3">
                    <div className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
                      <FileText className="size-4" />
                    </div>
                    <div className="min-w-0 space-y-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <Link
                          to={`/policies/${policy.policy_id}`}
                          state={navState}
                          className="text-sm font-medium after:absolute after:inset-0 focus-visible:outline-none focus-visible:after:rounded-lg focus-visible:after:ring-2 focus-visible:after:ring-ring"
                        >
                          {policy.name}
                        </Link>
                        <SystemBadge isSystem={policy.is_system} />
                      </div>
                      <p className="text-sm text-muted-foreground">{policy.description}</p>
                    </div>
                  </div>
                  <div className="relative z-10">
                    <RowActions items={policyActions(policy)} />
                  </div>
                </div>
              ))}
            </div>
          )}

          {data && data.total > 0 && (
            <div className="border-t pt-4">
              <DataTablePagination table={table} rowCount={data.total} />
            </div>
          )}
        </div>
      </InformationCard>

      <PolicyAssignDialog
        open={isDialogOpen}
        onOpenChange={setIsDialogOpen}
        serviceId={serviceId}
        existingPolicyIds={existingPolicyIds}
      />
    </>
  )
}
