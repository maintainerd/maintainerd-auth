import { useState } from "react"
import { useNavigate } from "react-router-dom"
import { Server, Eye } from "lucide-react"
import { InformationCard } from "@/components/card"
import { EmptyState } from "@/components/details"
import { DataTablePagination, usePaginationTable, RowActions, type RowActionItem } from "@/components/data-table"
import { useServiceApis } from "../hooks/useServiceApis"
import { type PaginationState } from "@tanstack/react-table"
import type { Api } from "@/services/api/api/types"
import { useTranslation } from "react-i18next"
import i18n from "@/i18n"
import { ListSkeleton } from "@maintainerd/maintainerd-ui"

interface ServiceApisTabProps {
  serviceId: string
}

const navState = (serviceId: string) => ({
  from: `/services/${serviceId}`,
  backLabel: i18n.t("services.header.backToDetails"),
})

export function ServiceApisTab({ serviceId }: ServiceApisTabProps) {
  const navigate = useNavigate()
  const { t } = useTranslation()
  const [pagination, setPagination] = useState<PaginationState>({
    pageIndex: 0,
    pageSize: 10,
  })

  const { data, isLoading, isError } = useServiceApis({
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

  const apiActions = (api: Api): RowActionItem[] => [
    {
      key: "view",
      label: t("services.actions.view"),
      icon: Eye,
      onSelect: () => navigate(`/apis/${api.api_id}`, { state: navState(serviceId) }),
    },
  ]

  return (
    <InformationCard
      title={t("services.apisTab.title")}
      description={t("services.apisTab.description")}
      icon={Server}
    >
      <div className="space-y-4">
        {isLoading && <ListSkeleton label={t("components.loadingScreen.loading")} />}

        {isError && (
          <p className="py-8 text-center text-sm text-destructive">{t("services.apisTab.loadError")}</p>
        )}

        {data && data.rows.length === 0 && (
          <EmptyState
            icon={Server}
            title={t("services.apisTab.emptyTitle")}
            description={t("services.apisTab.emptyDescription")}
          />
        )}

        {data && data.rows.length > 0 && (
          <div className="space-y-3">
            {data.rows.map((api) => (
              <div
                key={api.api_id}
                role="button"
                tabIndex={0}
                onClick={(e) => {
                  const target = e.target as HTMLElement
                  if (!e.currentTarget.contains(target) || target.closest("button, a")) return
                  navigate(`/apis/${api.api_id}`, { state: navState(serviceId) })
                }}
                onKeyDown={(e) => {
                  if (e.target !== e.currentTarget) return
                  if (e.key === "Enter" || e.key === " ") {
                    e.preventDefault()
                  navigate(`/apis/${api.api_id}`, { state: navState(serviceId) })
                  }
                }}
                data-md-listing-item
                className="flex cursor-pointer items-start justify-between gap-3 rounded-lg border p-4 transition-colors hover:bg-accent/50"
              >
                <div className="flex min-w-0 items-start gap-3">
                  <div className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
                    <Server className="size-4" />
                  </div>
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="text-sm font-medium">{api.display_name}</span>
                    </div>
                    <p className="text-sm text-muted-foreground">{api.description}</p>
                    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
                      <span className="font-mono">{api.name}</span>
                      {api.identifier && <span className="font-mono">{api.identifier}</span>}
                    </div>
                  </div>
                </div>
                <RowActions items={apiActions(api)} />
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
  )
}
