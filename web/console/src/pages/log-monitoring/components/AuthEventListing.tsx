import { useCallback, useMemo, useState } from "react"
import { useTranslation } from "react-i18next"
import { useSearchParams } from "react-router-dom"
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
import { AuthEventPanel } from "./AuthEventPanel"
import { useAuthEventsList, useExportAuthEvents } from "@/hooks/useAuthEvents"
import type { AuthEvent, AuthEventExportFilters } from "@/services/api/auth-events/types"
import { useToast } from "@/hooks/useToast"

// The server lists newest first and ignores any caller-chosen order (DAT-011).
const DEFAULT_SORT: SortingState = [{ id: "created_at", desc: true }]
// One `search` parameter: the server matches it against the event type OR the address.
const SEARCH_FIELDS = ["search"]
// The filters `GET /auth-events/export` accepts; the listing's own tab, sort and paging params are not.
const EXPORT_FILTER_KEYS = ["category", "severity", "result", "event_type", "ip_address", "search", "date_from", "date_to"] as const

/** Only the listing's state the export endpoint accepts as a filter. */
function exportFilters(searchParams: URLSearchParams) {
  const filters: AuthEventExportFilters = {}
  for (const key of EXPORT_FILTER_KEYS) {
    const value = searchParams.get(key)
    if (value) filters[key] = value
  }
  return filters
}

/** Saves a blob as a file through an `a[download]`. */
function saveBlob(blob: Blob, filename: string) {
  const href = URL.createObjectURL(blob)
  const anchor = document.createElement("a")
  anchor.href = href
  anchor.download = filename
  document.body.appendChild(anchor)
  anchor.click()
  anchor.remove()
  URL.revokeObjectURL(href)
}

export function AuthEventListing({ tableInCard }: { tableInCard?: boolean } = {}) {
  const { t } = useTranslation()
  const [opened, setOpened] = useState<AuthEvent | null>(null)
  const filterGroups: readonly FilterGroup[] = useMemo(
    () => [
      { key: "category", label: t("logMonitoring.list.filters.category"), options: ["AUTHN", "AUTHZ", "SESSION", "USER", "SYSTEM"] },
      { key: "severity", label: t("logMonitoring.list.filters.severity"), options: ["INFO", "WARN", "CRITICAL"] },
      { key: "result", label: t("logMonitoring.list.filters.result"), options: ["success", "failure"] },
    ],
    [t],
  )
  const [searchParams] = useSearchParams()

  const { showError } = useToast()
  const exportMutation = useExportAuthEvents()

  const handleExport = useCallback(async (format: "csv" | "json") => {
    try {
      const blob = await exportMutation.mutateAsync({ format, filters: exportFilters(searchParams) })
      saveBlob(blob, `auth-events.${format}`)
    } catch (error) {
      showError(error, t("logMonitoring.list.exportFailed"))
    }
  }, [exportMutation, searchParams, showError, t])

  return (
    <>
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
        onRowClick={setOpened}
        extraActions={
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="outline" size="sm" data-md-export-button>
                <Download className="h-4 w-4 mr-1" /> {t("logMonitoring.list.export")}
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem onClick={() => void handleExport("csv")}>CSV</DropdownMenuItem>
              <DropdownMenuItem onClick={() => void handleExport("json")}>JSON</DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        }
      />
      {opened && <AuthEventPanel event={opened} onClose={() => setOpened(null)} />}
    </>
  )
}
