import { useState } from "react"
import { Link, useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Server, Eye } from "lucide-react"
import { InformationCard } from "@/components/card"
import { EmptyState } from "@/components/details"
import { SystemBadge } from "@/components/badges"
import { DataTablePagination, usePaginationTable, RowActions, type RowActionItem } from "@/components/data-table"
import { useServicesByPolicy } from "../hooks/useServicesByPolicy"
import { type PaginationState } from "@tanstack/react-table"
import type { Service } from "@/services/api/services/types"
import { ListSkeleton } from "@maintainerd/maintainerd-ui"

interface PolicyServicesTabProps {
  policyId: string
}

export function PolicyServicesTab({ policyId }: PolicyServicesTabProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [pagination, setPagination] = useState<PaginationState>({
    pageIndex: 0,
    pageSize: 10,
  })

  const { data, isLoading, isError } = useServicesByPolicy({
    policyId,
    page: pagination.pageIndex + 1,
    limit: pagination.pageSize,
    sort_by: "name",
    sort_order: "asc",
  })

  const table = usePaginationTable({
    pagination,
    onPaginationChange: setPagination,
    pageCount: data?.total_pages ?? 0,
  })
  const services = data?.rows ?? []

  const navState = { from: `/policies/${policyId}`, backLabel: t("policies.details.backToPolicyDetails") }

  const serviceActions = (service: Service): RowActionItem[] => [
    {
      key: "view",
      label: t("policies.servicesTab.viewDetails"),
      icon: Eye,
      onSelect: () =>
        navigate(`/services/${service.service_id}`, { state: navState }),
    },
  ]

  return (
    <InformationCard
      title={t("policies.servicesTab.title")}
      description={t("policies.servicesTab.description")}
      icon={Server}
    >
      <div className="space-y-4">
        {isLoading && <ListSkeleton label={t("components.loadingScreen.loading")} />}

        {isError && (
          <p className="py-8 text-center text-sm text-destructive">{t("policies.servicesTab.loadFailed")}</p>
        )}

        {data && services.length === 0 && (
          <EmptyState
            icon={Server}
            title={t("policies.servicesTab.emptyTitle")}
            description={t("policies.servicesTab.emptyDescription")}
          />
        )}

        {services.length > 0 && (
          <div className="space-y-3">
            {services.map((service) => (
              <div
                key={service.service_id}
                // The name link covers the whole row (stretched link), so the row is
                // one link and the menu is a sibling control, never nested (UIX-323).
                data-md-listing-item
                className="relative flex items-start justify-between gap-3 rounded-lg border p-4 transition-colors hover:bg-accent/50"
              >
                <div className="flex min-w-0 items-start gap-3">
                  <div className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
                    <Server className="size-4" />
                  </div>
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <Link
                        to={`/services/${service.service_id}`}
                        state={navState}
                        className="text-sm font-medium after:absolute after:inset-0 focus-visible:outline-none focus-visible:after:rounded-lg focus-visible:after:ring-2 focus-visible:after:ring-ring"
                      >
                        {service.display_name}
                      </Link>
                      <SystemBadge isSystem={service.is_system} />
                    </div>
                    <p className="text-sm text-muted-foreground">{service.description}</p>
                    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
                      <span className="font-mono">{service.name}</span>
                    </div>
                  </div>
                </div>
                <div className="relative z-10">
                  <RowActions items={serviceActions(service)} />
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
  )
}
