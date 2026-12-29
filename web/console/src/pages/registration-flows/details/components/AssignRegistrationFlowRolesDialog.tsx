import { useState, useEffect } from "react"
import { Plus, Search, Shield } from "lucide-react"
import {
  Button,
  Input,
  Label,
  Dialog,
  DialogContent,
  DialogFooter,
  ListSkeleton,
  DialogHead,
  PickCount,
} from "@maintainerd/maintainerd-ui"
import { useRoles } from "@/hooks/useRoles"
import { useAssignRegistrationFlowRoles } from "@/hooks/useRegistrationFlows"
import { useDebouncedSearch } from "@/hooks/useDebouncedSearch"
import { useSubmitOnce } from "@/hooks/useSubmitOnce"
import { useToast } from "@/hooks/useToast"
import { assignableFlowRoles } from "../utils"
import { SelectableOptionRow } from "@/components/inputs"
import { useTranslation } from "react-i18next"

interface AssignRegistrationFlowRolesDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  registrationFlowId: string
  existingRoleIds: string[]
}

export function AssignRegistrationFlowRolesDialog({
  open,
  onOpenChange,
  registrationFlowId,
  existingRoleIds,
}: AssignRegistrationFlowRolesDialogProps) {
  const [selectedRoles, setSelectedRoles] = useState<string[]>([])
  // The search is sent to the server: filtering the first 100 roles in the
  // browser made role 101 and later impossible to assign (UIX-225). The rows of
  // the search before are filtered here until the answer is there.
  const { searchInput, debouncedValue: searchQuery, handleSearchChange, handleKeyDown, setSearchValue } = useDebouncedSearch()

  const { t } = useTranslation()
  const { showSuccess, showError } = useToast()
  const assignRolesMutation = useAssignRegistrationFlowRoles()

  // Fetch all roles — only while the dialog is open, so opening the details page
  // doesn't pull 100 roles nobody asked for (mirrors AssignUserRolesDialog).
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

  // Select All acts on the rows the list shows (assignable, matching the search),
  // never on roles it hides, which the server would refuse (UIX-301).
  const handleSelectAll = () => {
    const listedIds = filteredRoles.map(role => role.role_id)
    setSelectedRoles(prev =>
      listedIds.every(id => prev.includes(id))
        ? prev.filter(id => !listedIds.includes(id))
        : [...new Set([...prev, ...listedIds])]
    )
  }

  const handleSubmit = useSubmitOnce(async () => {
    if (selectedRoles.length === 0) {
      showError(t("registrationFlows.assignRoles.selectError"))
      return
    }

    try {
      await assignRolesMutation.mutateAsync({
        registrationFlowId,
        data: { role_ids: selectedRoles }
      })

      showSuccess(t("registrationFlows.assignRoles.success", { count: selectedRoles.length }))
      onOpenChange(false)
    } catch (error) {
      showError(error)
    }
  })

  const isLoading = assignRolesMutation.isPending

  // A registration flow is redeemed from a public link, so the backend refuses
  // system roles, inactive roles, and any role carrying an administrative
  // permission. System and inactive are visible here, so filter them out rather
  // than letting the operator pick something that will be rejected on save. The
  // administrative-permission case needs each role's permission set, so it stays
  // a server-side refusal whose message names the offending permission.
  const assignableRoles = assignableFlowRoles(rolesData?.rows).filter(
    role => !existingRoleIds.includes(role.role_id)
  )

  const filteredRoles = assignableRoles.filter(role =>
    role.name.toLowerCase().includes(searchInput.trim().toLowerCase()) ||
    role.description.toLowerCase().includes(searchInput.trim().toLowerCase())
  )

  const availableRolesCount = assignableRoles.length
  const allListedSelected =
    filteredRoles.length > 0 && filteredRoles.every(role => selectedRoles.includes(role.role_id))
  const isSearching = isLoadingRoles || ((searchInput !== searchQuery || isPlaceholderData) && filteredRoles.length === 0)

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-2xl max-h-[90vh] overflow-y-auto">
        <DialogHead
          icon={Shield}
          title={t("registrationFlows.assignRoles.title")}
          description={t("registrationFlows.assignRoles.description")}
        />

        <div className="space-y-4 pb-1">
          {/* Search and Select All */}
          <div className="space-y-3">
            <div className="flex items-center justify-between">
              <Label>{t("registrationFlows.assignRoles.selectLabel")}</Label>
              {filteredRoles.length > 0 && (
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={handleSelectAll}
                  className="h-7 text-xs"
                >
                  {allListedSelected
                    ? t("registrationFlows.assignRoles.deselectAll")
                    : t("registrationFlows.assignRoles.selectAll")}
                </Button>
              )}
            </div>

            {/* Search */}
            <div className="relative">
              <Search className="absolute left-2 top-2.5 h-4 w-4 text-muted-foreground" />
              <Input
                placeholder={t("registrationFlows.assignRoles.searchPlaceholder")}
                value={searchInput}
                onChange={(e) => handleSearchChange(e.target.value)}
                onKeyDown={handleKeyDown}
                className="pl-8"
              />
            </div>
          </div>

          {/* Roles List */}
          <div data-pick-list className="max-h-[400px] divide-y overflow-y-auto rounded-lg border">
            {isSearching ? (
              <ListSkeleton rows={3} label={t("registrationFlows.assignRoles.loading")} className="p-3" />
            ) : filteredRoles.length === 0 ? (
              <div className="p-8 text-center text-muted-foreground">
                {searchInput
                  ? t("registrationFlows.assignRoles.noResults")
                  : availableRolesCount === 0
                  ? t("registrationFlows.assignRoles.allAssigned")
                  : t("registrationFlows.assignRoles.noneAvailable")}
              </div>
            ) : (
              filteredRoles.map((role) => (
                <SelectableOptionRow
                  key={role.role_id}
                  selected={selectedRoles.includes(role.role_id)}
                  onToggle={() => handleRoleToggle(role.role_id)}
                  title={role.name}
                  description={role.description}
                />
              ))
            )}
          </div>

        </div>

        <DialogFooter>
          {selectedRoles.length > 0 && <PickCount>{t("registrationFlows.assignRoles.selected", { count: selectedRoles.length })}</PickCount>}
          <Button
            variant="outline"
            onClick={() => onOpenChange(false)}
            disabled={isLoading}
          >
            {t("common.actions.cancel")}
          </Button>
          <Button
            onClick={handleSubmit}
            disabled={selectedRoles.length === 0}
            loading={isLoading}
            loadingText={t("common.actions.assigning")}
          >
            <Plus className="mr-2 h-4 w-4" />
            {t("registrationFlows.assignRoles.submit")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
