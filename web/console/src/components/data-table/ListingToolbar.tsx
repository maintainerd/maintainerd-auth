import type { ReactNode } from "react"
import type { Table } from "@tanstack/react-table"
import { Plus } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Button, Input } from "@maintainerd/maintainerd-ui"
import { useDebouncedSearch } from "@/hooks/useDebouncedSearch"
import { FilterPopover } from "./FilterPopover"
import { DataTableViewOptions } from "./DataTableViewOptions"
import type { FilterGroup, ListingFilters } from "./useServerDataTable"

interface ListingToolbarProps<TRow> {
  table: Table<TRow>
  search: string
  onSearchChange: (value: string) => void
  searchPlaceholder: string
  filterGroups?: readonly FilterGroup[]
  filters: ListingFilters
  onFiltersChange: (filters: ListingFilters) => void
  /** Renders the primary "New …" button when provided. */
  onCreate?: () => void
  createLabel?: string
  /** Extra action elements rendered after the column-toggle and before create. */
  extraActions?: ReactNode
}

/**
 * The shared listing toolbar: white search input + checkbox Filters popover +
 * column visibility + an optional create action — all sized/coloured to the
 * standard so no listing page re-implements it.
 */
export function ListingToolbar<TRow>({
  table,
  search,
  onSearchChange,
  searchPlaceholder,
  filterGroups = [],
  filters,
  onFiltersChange,
  onCreate,
  createLabel,
  extraActions,
}: ListingToolbarProps<TRow>) {
  const { t } = useTranslation()
  const { searchInput, handleSearchChange, handleKeyDown } = useDebouncedSearch({
    initialValue: search,
    delay: 500,
    onDebouncedChange: onSearchChange,
  })

  return (
    <div className="flex flex-col gap-4 sm:flex-row sm:flex-wrap sm:items-center sm:justify-between">
      <div className="flex min-w-0 flex-1 basis-auto items-center gap-2 sm:min-w-72">
        <Input
          placeholder={searchPlaceholder}
          aria-label={searchPlaceholder}
          value={searchInput}
          onChange={(e) => handleSearchChange(e.target.value)}
          onKeyDown={handleKeyDown}
          className="w-full min-w-0 bg-background sm:max-w-80"
        />

        <FilterPopover groups={filterGroups} filters={filters} onFiltersChange={onFiltersChange} />
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <DataTableViewOptions table={table} />
        {extraActions}
        {onCreate && (
          <Button onClick={onCreate}>
            <Plus className="h-4 w-4 sm:mr-2" />
            <span className="sr-only sm:not-sr-only">{createLabel ?? t("components.dataTable.new")}</span>
          </Button>
        )}
      </div>
    </div>
  )
}
