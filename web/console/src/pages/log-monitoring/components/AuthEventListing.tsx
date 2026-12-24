import { useCallback, useMemo } from "react"
import { useTranslation } from "react-i18next"
import { useNavigate, useSearchParams } from "react-router-dom"
import { Download } from "lucide-react"
import {
  Button,
  DropdownMenu,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@maintainerd/maintainerd-ui"
import { DropdownMenuContent } from "@/components/dropdown-menu"
import type { SortingState } from "@tanstack/react-table"
import { ResourceListing, type FilterGroup } from "@/components/data-table"
import { authEventColumns } from "./AuthEventColumns"
import { useAuthEventsList } from "@/hooks/useAuthEvents"
import { API_ENDPOINTS } from "@/services/api/config"

const DEFAULT_SORT: SortingState = [{ id: "created_at", desc: false }]
const SEARCH_FIELDS = ["event_type", "ip_address"]

function buildExportUrl(format: "csv" | "json", searchParams: URLSearchParams): string {
  const params = new URLSearchParams(searchParams)
  params.set("format", format)
  params.delete("page")
  params.delete("limit")
  return `${API_ENDPOINTS.AUTH_EVENTS}/export?${params.toString()}`
}

export function AuthEventListing({ tableInCard }: { tableInCard?: boolean } = {}) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const filterGroups: readonly FilterGroup[] = useMemo(
    () => [
      { key: "category", label: t("logMonitoring.list.filters.category"), options: ["AUTHN", "AUTHZ", "SESSION", "USER", "SYSTEM"] },
      { key: "severity", label: t("logMonitoring.list.filters.severity"), options: ["INFO", "WARN", "CRITICAL"] },
      { key: "result", label: t("logMonitoring.list.filters.result"), options: ["success", "failure"] },
    ],
    [t],
  )
  const [searchParams] = useSearchParams()

  const handleExport = useCallback((format: "csv" | "json") => {
    const url = buildExportUrl(format, searchParams)
    window.open(url, "_blank", "noopener,noreferrer")
  }, [searchParams])

  return (
    <ResourceListing
      tableInCard={tableInCard}
      columns={authEventColumns}
      defaultSort={DEFAULT_SORT}
      searchFields={SEARCH_FIELDS}
      searchPlaceholder={t("logMonitoring.list.searchPlaceholder")}
      useData={useAuthEventsList}
      filterGroups={filterGroups}
      emptyTitle={t("logMonitoring.list.emptyTitle")}
      emptyDescription={t("logMonitoring.list.emptyDescription")}
      onRowClick={(event) => navigate(`/logs/${event.auth_event_id}`)}
      extraActions={
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button variant="outline" size="sm" data-md-export-button>
              <Download className="h-4 w-4 mr-1" /> {t("logMonitoring.list.export")}
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem onClick={() => handleExport("csv")}>CSV</DropdownMenuItem>
            <DropdownMenuItem onClick={() => handleExport("json")}>JSON</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      }
    />
  )
}
