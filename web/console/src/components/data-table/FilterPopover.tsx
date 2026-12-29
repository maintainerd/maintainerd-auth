import { useState } from "react"
import { Filter } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Badge, Button, Checkbox, Label, Popover, PopoverContent, PopoverTrigger, cn } from "@maintainerd/maintainerd-ui"
import type { FilterGroup, ListingFilters } from "./useServerDataTable"

/** The Filters button of a list, with a tick box for every option. Nothing when there is nothing to filter by. */
export function FilterPopover({ groups, filters, onFiltersChange }: {
  groups: readonly FilterGroup[]
  filters: ListingFilters
  onFiltersChange: (filters: ListingFilters) => void
}) {
  const { t } = useTranslation()
  const [isFilterOpen, setIsFilterOpen] = useState(false)

  const toggleValue = (key: string, value: string, checked: boolean) => {
    const current = filters[key] ?? []
    onFiltersChange({
      ...filters,
      [key]: checked ? [...current, value] : current.filter((v) => v !== value),
    })
  }

  const clearAll = () => {
    const cleared: ListingFilters = {}
    for (const group of groups) cleared[group.key] = []
    onFiltersChange(cleared)
  }

  const activeFilterCount = groups.reduce(
    (count, group) => count + (filters[group.key]?.length ? 1 : 0),
    0,
  )

  if (groups.length === 0) return null

  return (
    <Popover open={isFilterOpen} onOpenChange={setIsFilterOpen}>
      <PopoverTrigger asChild>
        <Button data-md-filter-button variant="outline" className="relative bg-background">
          <Filter className="h-4 w-4 sm:mr-2" />
          <span className="sr-only sm:not-sr-only">{t("components.dataTable.filters")}</span>
          {activeFilterCount > 0 && (
            <Badge variant="destructive" className="ml-2 h-5 w-5 rounded-full p-0 text-xs">
              {activeFilterCount}
            </Badge>
          )}
        </Button>
      </PopoverTrigger>
      <PopoverContent className="w-80" align="start">
        <div className="space-y-4">
          <div className="flex items-center justify-between">
            <h4 className="font-medium">{t("components.dataTable.filters")}</h4>
            {activeFilterCount > 0 && (
              <Button variant="ghost" size="sm" onClick={clearAll}>
                {t("components.dataTable.clearAllFilters")}
              </Button>
            )}
          </div>

          {groups.map((group) => (
            <div key={group.key} className="space-y-2">
              <Label className="text-sm font-medium">{group.label}</Label>
              <div className="grid grid-cols-2 gap-2">
                {group.options.map((option) => (
                  <div key={option} className="flex items-center space-x-2">
                    <Checkbox
                      id={`${group.key}-${option}`}
                      checked={filters[group.key]?.includes(option) ?? false}
                      onCheckedChange={(checked) => toggleValue(group.key, option, checked === true)}
                    />
                    <Label htmlFor={`${group.key}-${option}`} className={cn("text-sm", !group.optionLabel && "capitalize")}>
                      {group.optionLabel?.(option) ?? option}
                    </Label>
                  </div>
                ))}
              </div>
            </div>
          ))}
        </div>
      </PopoverContent>
    </Popover>
  )
}
