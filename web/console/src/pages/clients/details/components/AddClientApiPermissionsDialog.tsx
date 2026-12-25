import { useState, useEffect } from "react"
import { useTranslation } from "react-i18next"
import { Search, Plus } from "lucide-react"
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
import { usePermissions } from "@/hooks/usePermissions"
import { useAddClientApiPermissions } from "@/hooks/useClients"
import { useToast } from "@/hooks/useToast"

/** One page is all the picker fetches; the search narrows it on the server. */
const PAGE_LIMIT = 100

interface AddClientApiPermissionsDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  clientId: string
  apiId: string
  apiName: string
  existingPermissionIds: string[]
}

export function AddClientApiPermissionsDialog({
  open,
  onOpenChange,
  clientId,
  apiId,
  apiName,
  existingPermissionIds
}: AddClientApiPermissionsDialogProps) {
  const { t } = useTranslation()
  const [selectedPermissions, setSelectedPermissions] = useState<string[]>([])

  const { showSuccess, showError } = useToast()
  const addClientApiPermissionsMutation = useAddClientApiPermissions()

  // The search is sent to the server (`search` matches name or description), not
  // applied to the first page: filtering 100 loaded rows in the browser made
  // permission 101 and later impossible to add (UIX-225).
  const { searchInput, debouncedValue: permissionSearchQuery, handleSearchChange, handleKeyDown, setSearchValue } =
    useDebouncedSearch()

  const { data: permissionsData, isLoading: isLoadingPermissions, isPlaceholderData } = usePermissions({
    api_id: apiId,
    page: 1,
    limit: PAGE_LIMIT,
    sort_by: 'name',
    sort_order: 'asc',
    search: permissionSearchQuery || undefined,
  })
  // The rows still answer the previous search: Select All would take rows the
  // caller has just filtered out (UIX-324).
  const isListStale = searchInput !== permissionSearchQuery || isPlaceholderData

  // Reset form when dialog opens/closes
  useEffect(() => {
    if (!open) {
      setSelectedPermissions([])
      setSearchValue("")
    }
  }, [open, setSearchValue])

  const handlePermissionToggle = (permissionId: string) => {
    setSelectedPermissions(prev =>
      prev.includes(permissionId)
        ? prev.filter(id => id !== permissionId)
        : [...prev, permissionId]
    )
  }

  const handleSelectAllPermissions = () => {
    if (!availablePermissions) return
    
    const allPermissionIds = availablePermissions.map(p => p.permission_id)
    if (selectedPermissions.length === allPermissionIds.length) {
      setSelectedPermissions([])
    } else {
      setSelectedPermissions(allPermissionIds)
    }
  }

  const handleSubmit = async () => {
    if (selectedPermissions.length === 0) {
      showError(t("clients.addPermissions.selectAtLeastOne"))
      return
    }

    try {
      await addClientApiPermissionsMutation.mutateAsync({
        clientId,
        apiId,
        data: {
          permission_ids: selectedPermissions
        }
      })

      showSuccess(t("clients.addPermissions.added", { count: selectedPermissions.length }))
      onOpenChange(false)
    } catch (error) {
      showError(error)
    }
  }

  const isLoading = addClientApiPermissionsMutation.isPending

  // Filter out permissions that are already added to the client API
  const availablePermissions = permissionsData?.rows.filter(
    permission => !existingPermissionIds.includes(permission.permission_id)
  ) || []

  const hasMoreMatches = (permissionsData?.total ?? 0) > (permissionsData?.rows.length ?? 0)

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-2xl max-h-[90vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{t("clients.addPermissions.title", { name: apiName })}</DialogTitle>
          <DialogDescription>
            {t("clients.addPermissions.description")}
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-4 py-4">
          <div className="space-y-3">
            <div className="flex items-center justify-between">
              <Label>{t("clients.addApi.selectPermissions")}</Label>
              {availablePermissions.length > 0 && (
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={handleSelectAllPermissions}
                  disabled={isListStale}
                  className="h-7 text-xs"
                >
                  {selectedPermissions.length === availablePermissions.length
                    ? t("clients.assignRoles.deselectAll")
                    : t("clients.assignRoles.selectAll")}
                </Button>
              )}
            </div>

            {/* Search Permissions */}
            <div className="relative">
              <Search className="absolute left-2 top-2.5 h-4 w-4 text-muted-foreground" />
              <Input
                placeholder={t("clients.addApi.searchPermissions")}
                value={searchInput}
                onChange={(e) => handleSearchChange(e.target.value)}
                onKeyDown={handleKeyDown}
                className="pl-8"
              />
            </div>

            {/* Permissions List */}
            <div className="border rounded-lg max-h-[400px] overflow-y-auto">
              {isLoadingPermissions && (
                <ListSkeleton rows={3} label={t("clients.addApi.loadingPermissions")} className="p-3" />
              )}

              {!isLoadingPermissions && availablePermissions.length === 0 && (
                <div className="text-center py-8 text-muted-foreground text-sm">
                  {permissionSearchQuery
                    ? t("clients.addApi.noPermissionMatch")
                    : t("clients.addPermissions.allAdded")}
                </div>
              )}

              {!isLoadingPermissions && availablePermissions.length > 0 && (
                <div className="divide-y">
                  {availablePermissions.map((permission) => (
                    <div
                      key={permission.permission_id}
                      className="flex items-start gap-3 p-3 hover:bg-accent/50 transition-colors"
                    >
                      <Checkbox
                        id={permission.permission_id}
                        checked={selectedPermissions.includes(permission.permission_id)}
                        onCheckedChange={() => handlePermissionToggle(permission.permission_id)}
                        disabled={isLoading}
                      />
                      <label
                        htmlFor={permission.permission_id}
                        className="flex-1 cursor-pointer"
                      >
                        <div className="font-medium font-mono text-sm">{permission.name}</div>
                        <div className="text-xs text-muted-foreground mt-0.5">
                          {permission.description}
                        </div>
                      </label>
                    </div>
                  ))}
                </div>
              )}
            </div>

            {!isLoadingPermissions && hasMoreMatches && (
              <p className="text-xs text-muted-foreground">
                {t("clients.addPermissions.moreMatches", { shown: permissionsData?.rows.length ?? 0, total: permissionsData?.total ?? 0 })}
              </p>
            )}

            {selectedPermissions.length > 0 && (
              <p className="text-sm text-muted-foreground">
                {t("clients.addApi.permissionsSelected", { count: selectedPermissions.length })}
              </p>
            )}
          </div>
        </div>

        <DialogFooter>
          <Button
            type="button"
            variant="outline"
            onClick={() => onOpenChange(false)}
            disabled={isLoading}
          >
            {t("common.actions.cancel")}
          </Button>
          <Button
            type="button"
            onClick={handleSubmit}
            disabled={selectedPermissions.length === 0 || isLoading}
            className="gap-2"
          >
            {isLoading ? (
              <>{t("common.actions.adding")}</>
            ) : (
              <>
                <Plus className="h-4 w-4" />
                {t("clients.addPermissions.submit")}
              </>
            )}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}


