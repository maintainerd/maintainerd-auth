import { useState, useEffect, type FormEvent } from "react"
import { useTranslation } from "react-i18next"
import { Plus, Search, Shield } from "lucide-react"
import {
  Button,
  Input,
  Label,
  Checkbox,
  Dialog,
  DialogContent,
  DialogFooter,
  ListSkeleton,
  DialogHead,
  PickCount,
} from "@maintainerd/maintainerd-ui"
import { useRoles } from "@/hooks/useRoles"
import { useAssignUserRoles } from "@/hooks/useUsers"
import { useToast } from "@/hooks/useToast"
import { useDebouncedSearch } from "@/hooks/useDebouncedSearch"
import { useSubmitOnce } from "@/hooks/useSubmitOnce"

interface AssignUserRolesDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  userId: string
  existingRoleIds: string[]
}

export function AssignUserRolesDialog({
  open,
  onOpenChange,
  userId,
  existingRoleIds,
}: AssignUserRolesDialogProps) {
  const { t } = useTranslation()
  const [selectedRoles, setSelectedRoles] = useState<string[]>([])
  // The search is sent to the server: filtering the first 100 roles in the
  // browser made role 101 and later impossible to assign (UIX-225). The rows of
  // the search before are filtered here until the answer is there.
  const { searchInput, debouncedValue: searchQuery, handleSearchChange, handleKeyDown, setSearchValue } = useDebouncedSearch()

  const { showSuccess, showError } = useToast()
  const assignRolesMutation = useAssignUserRoles()

  // Fetch all roles — only while the dialog is open.
  const { data: rolesData, isLoading: isLoadingRoles, isPlaceholderData } = useRoles(
    {
      page: 1,
      limit: 100,
      sort_by: 'name',
      sort_order: 'asc',
      search: searchQuery || undefined,
    },
    { enabled: open }
  )

  // Reset form when dialog opens/closes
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

  // Select All acts on the rows the list shows, never on roles it hides (UIX-301).
  const handleSelectAll = () => {
    const listedIds = filteredRoles.map(role => role.role_id)
    setSelectedRoles(prev =>
      listedIds.every(id => prev.includes(id))
        ? prev.filter(id => !listedIds.includes(id))
        : [...new Set([...prev, ...listedIds])]
    )
  }

  const submitRoles = useSubmitOnce(async () => {
    if (selectedRoles.length === 0) {
      showError(t("users.assignRolesDialog.selectRequired"))
      return
    }

    try {
      await assignRolesMutation.mutateAsync({
        userId,
        data: { role_ids: selectedRoles }
      })

      showSuccess(t("users.assignRolesDialog.assigned", { count: selectedRoles.length }))
      onOpenChange(false)
    } catch (error) {
      showError(error)
    }
  })

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault()
    void submitRoles()
  }

  const isLoading = assignRolesMutation.isPending

  // Filter roles based on search query and exclude already assigned roles
  const filteredRoles = rolesData?.rows?.filter(role =>
    !existingRoleIds.includes(role.role_id) &&
    (role.name.toLowerCase().includes(searchInput.trim().toLowerCase()) ||
    (role.description ?? "").toLowerCase().includes(searchInput.trim().toLowerCase()))
  ) ?? []

  const allListedSelected = filteredRoles.length > 0 && filteredRoles.every(role => selectedRoles.includes(role.role_id))
  const isSearching = isLoadingRoles || ((searchInput !== searchQuery || isPlaceholderData) && filteredRoles.length === 0)

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-2xl max-h-[90vh] overflow-y-auto">
        <DialogHead
          icon={Shield}
          title={t("users.assignRolesDialog.title")}
          description={t("users.assignRolesDialog.description")}
        />

        <div className="space-y-4 pb-1">
          {/* Search and Select All */}
          <div className="space-y-3">
            <div className="flex items-center justify-between">
              <Label>{t("users.assignRolesDialog.selectRoles")}</Label>
              {filteredRoles.length > 0 && (
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={handleSelectAll}
                  className="h-7 text-xs"
                >
                  {allListedSelected
                    ? t("users.assignRolesDialog.deselectAll")
                    : t("users.assignRolesDialog.selectAll")}
                </Button>
              )}
            </div>

            {/* Search */}
            <div className="relative">
              <Search className="absolute left-2 top-2.5 h-4 w-4 text-muted-foreground" />
              <Input
                placeholder={t("users.assignRolesDialog.searchPlaceholder")}
                value={searchInput}
                onChange={(e) => handleSearchChange(e.target.value)}
                onKeyDown={handleKeyDown}
                className="pl-8"
              />
            </div>
          </div>

          {/* Roles List */}
          <div data-pick-list className="max-h-[400px] divide-y overflow-y-auto rounded-lg border">
            {isSearching && (
              <ListSkeleton rows={3} label={t("users.assignRolesDialog.loading")} className="p-3" />
            )}

            {!isSearching && filteredRoles.length === 0 && (
              <div className="text-center py-8 text-muted-foreground text-sm">
                {searchInput
                  ? t("users.assignRolesDialog.noMatches")
                  : t("users.assignRolesDialog.allAssigned")}
              </div>
            )}

            {!isSearching && filteredRoles.length > 0 && (
              <div className="divide-y">
                {filteredRoles.map((role) => (
                  <div
                    key={role.role_id}
                    data-pick-row
                className="flex items-center gap-3 px-3.5 py-2.5"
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
                        <span className="text-sm font-medium">{role.name}</span>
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

        </div>

        <DialogFooter>
          {selectedRoles.length > 0 && <PickCount>{t("users.assignRolesDialog.selected", { count: selectedRoles.length })}</PickCount>}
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
                  {t("users.assignRolesDialog.submit")}
                </>
              )}
            </Button>
          </form>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
