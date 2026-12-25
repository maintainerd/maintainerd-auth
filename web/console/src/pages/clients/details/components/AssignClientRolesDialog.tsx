import { useState, useEffect, type FormEvent } from "react"
import { Plus, Search } from "lucide-react"
import { useTranslation } from "react-i18next"
import {
  Button,
  Input,
  Label,
  Checkbox,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  ListSkeleton,
} from "@maintainerd/maintainerd-ui"
import { useDebouncedSearch } from "@/hooks/useDebouncedSearch"
import { useRoles } from "@/hooks/useRoles"
import { useAddClientRole } from "@/hooks/useClients"
import { useSubmitOnce } from "@/hooks/useSubmitOnce"
import { useToast } from "@/hooks/useToast"

/** One page is all the picker fetches; the search narrows it on the server. */
const PAGE_LIMIT = 100

interface AssignClientRolesDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  clientId: string
  existingRoleIds: string[]
}

export function AssignClientRolesDialog({
  open,
  onOpenChange,
  clientId,
  existingRoleIds,
}: AssignClientRolesDialogProps) {
  const { t } = useTranslation()
  const [selectedRoles, setSelectedRoles] = useState<string[]>([])

  const { showSuccess, showError } = useToast()
  const addRoleMutation = useAddClientRole(clientId)

  // The search is sent to the server (`search` matches name or description), not
  // applied to the first page: filtering 100 loaded rows in the browser made
  // role 101 and later impossible to assign (UIX-225).
  const { searchInput, debouncedValue: searchQuery, handleSearchChange, handleKeyDown, setSearchValue } =
    useDebouncedSearch()

  const { data: rolesData, isLoading: isLoadingRoles, isPlaceholderData } = useRoles(
    {
      page: 1,
      limit: PAGE_LIMIT,
      sort_by: 'name',
      sort_order: 'asc',
      search: searchQuery || undefined,
    },
    { enabled: open }
  )
  // The rows still answer the previous search: Select All would take rows the
  // caller has just filtered out (UIX-324).
  const isListStale = searchInput !== searchQuery || isPlaceholderData

  useEffect(() => {
    if (!open) {
      setSelectedRoles([])
      setSearchValue("")
    }
  }, [open, setSearchValue])

  const handleRoleToggle = (roleId: string) => {
    setSelectedRoles(prev =>
      prev.includes(roleId)
        ? prev.filter(id => id !== roleId)
        : [...prev, roleId]
    )
  }

  const handleSelectAll = () => {
    const availableRoles = (rolesData?.rows ?? []).filter(
      role => !existingRoleIds.includes(role.role_id)
    )
    const availableRoleIds = availableRoles.map(r => r.role_id)

    if (selectedRoles.length === availableRoleIds.length) {
      setSelectedRoles([])
    } else {
      setSelectedRoles(availableRoleIds)
    }
  }

  // A second click while the request is in flight is ignored (UIX-226).
  const submit = useSubmitOnce(async () => {
    if (selectedRoles.length === 0) {
      showError(t("clients.assignRoles.selectAtLeastOne"))
      return
    }

    try {
      await Promise.all(
        selectedRoles.map(roleId => addRoleMutation.mutateAsync(roleId))
      )

      showSuccess(t("clients.assignRoles.assigned", { count: selectedRoles.length }))
      onOpenChange(false)
    } catch (error) {
      showError(error)
    }
  })

  // preventDefault stays outside the once-guard: a blocked second submit must not reload the page.
  const handleSubmit = (e?: FormEvent) => {
    e?.preventDefault()
    void submit()
  }

  const isLoading = addRoleMutation.isPending

  const filteredRoles = rolesData?.rows?.filter(
    role => !existingRoleIds.includes(role.role_id)
  ) ?? []

  const availableRolesCount = filteredRoles.length
  const hasMoreMatches = (rolesData?.total ?? 0) > (rolesData?.rows?.length ?? 0)

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-2xl max-h-[90vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{t("clients.assignRoles.title")}</DialogTitle>
          <DialogDescription>
            {t("clients.assignRoles.description")}
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-4 py-4">
          <div className="space-y-3">
            <div className="flex items-center justify-between">
              <Label>{t("clients.assignRoles.selectRoles")}</Label>
              {availableRolesCount > 0 && (
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={handleSelectAll}
                  disabled={isListStale}
                  className="h-7 text-xs"
                >
                  {selectedRoles.length === availableRolesCount
                    ? t("clients.assignRoles.deselectAll")
                    : t("clients.assignRoles.selectAll")}
                </Button>
              )}
            </div>

            <div className="relative">
              <Search className="absolute left-2 top-2.5 h-4 w-4 text-muted-foreground" />
              <Input
                placeholder={t("clients.assignRoles.searchPlaceholder")}
                value={searchInput}
                onChange={(e) => handleSearchChange(e.target.value)}
                onKeyDown={handleKeyDown}
                className="pl-8"
              />
            </div>
          </div>

          <div className="border rounded-lg max-h-[400px] overflow-y-auto">
            {isLoadingRoles && (
              <ListSkeleton rows={3} label={t("clients.assignRoles.loading")} className="p-3" />
            )}

            {!isLoadingRoles && filteredRoles.length === 0 && (
              <div className="text-center py-8 text-muted-foreground text-sm">
                {searchQuery
                  ? t("clients.assignRoles.noMatch")
                  : t("clients.assignRoles.allAssigned")}
              </div>
            )}

            {!isLoadingRoles && filteredRoles.length > 0 && (
              <div className="divide-y">
                {filteredRoles.map((role) => (
                  <div
                    key={role.role_id}
                    className="flex items-start gap-3 p-3 hover:bg-accent/50 transition-colors"
                  >
                    <Checkbox
                      id={role.role_id}
                      checked={selectedRoles.includes(role.role_id)}
                      onCheckedChange={() => handleRoleToggle(role.role_id)}
                      disabled={isLoading}
                    />
                    <label
                      htmlFor={role.role_id}
                      className="flex-1 cursor-pointer"
                    >
                      <div className="flex items-center gap-2">
                        <span className="font-medium">{role.name}</span>
                        {role.is_system && (
                          <span className="text-xs px-1.5 py-0.5 rounded bg-secondary text-secondary-foreground">
                            {t("common.labels.system")}
                          </span>
                        )}
                        {role.is_default && (
                          <span className="text-xs px-1.5 py-0.5 rounded border">
                            {t("common.labels.default")}
                          </span>
                        )}
                      </div>
                      <div className="text-xs text-muted-foreground mt-0.5">
                        {role.description}
                      </div>
                    </label>
                  </div>
                ))}
              </div>
            )}
          </div>

          {!isLoadingRoles && hasMoreMatches && (
            <p className="text-xs text-muted-foreground">
              {t("clients.assignRoles.moreMatches", { shown: rolesData?.rows?.length ?? 0, total: rolesData?.total ?? 0 })}
            </p>
          )}

          {selectedRoles.length > 0 && (
            <p className="text-sm text-muted-foreground">
              {t("clients.assignRoles.selected", { count: selectedRoles.length })}
            </p>
          )}
        </div>

        <DialogFooter>
          <form onSubmit={handleSubmit} className="contents">
            <Button
              type="button"
              variant="outline"
              onClick={() => onOpenChange(false)}
              disabled={isLoading}
            >
              {t("common.actions.cancel")}
            </Button>
            <Button
              type="submit"
              disabled={selectedRoles.length === 0 || isLoading}
              className="gap-2"
            >
              {isLoading ? (
                <>{t("common.actions.assigning")}</>
              ) : (
                <>
                  <Plus className="h-4 w-4" />
                  {t("clients.assignRoles.submit")}
                </>
              )}
            </Button>
          </form>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
