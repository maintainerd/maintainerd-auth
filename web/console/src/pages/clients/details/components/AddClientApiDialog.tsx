import { useState, useEffect, useId } from "react"
import { Trans, useTranslation } from "react-i18next"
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
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  Popover,
  PopoverContent,
  PopoverTrigger,
  ListSkeleton,
} from "@maintainerd/maintainerd-ui"
import { useApis } from "@/hooks/useApis"
import { usePermissions } from "@/hooks/usePermissions"
import { useAddClientApis, useAddClientApiPermissions } from "@/hooks/useClients"
import { useSubmitOnce } from "@/hooks/useSubmitOnce"
import { useToast } from "@/hooks/useToast"
import type { Api } from "@/services/api/api/types"

interface AddClientApiDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  clientId: string
}

export function AddClientApiDialog({ open, onOpenChange, clientId }: AddClientApiDialogProps) {
  const { t } = useTranslation()
  const [apiSearchOpen, setApiSearchOpen] = useState(false)
  const [selectedApi, setSelectedApi] = useState<Api | null>(null)
  const [selectedPermissions, setSelectedPermissions] = useState<string[]>([])
  const [permissionSearchQuery, setPermissionSearchQuery] = useState("")

  const { showSuccess, showError } = useToast()
  const addClientApisMutation = useAddClientApis()
  const addClientApiPermissionsMutation = useAddClientApiPermissions()

  // Fetch all APIs
  const { data: apisData, isLoading: isLoadingApis } = useApis({
    page: 1,
    limit: 100,
    sort_by: 'display_name',
    sort_order: 'asc'
  })

  // Fetch permissions for selected API
  const { data: permissionsData, isLoading: isLoadingPermissions } = usePermissions({
    api_id: selectedApi?.api_id,
    page: 1,
    limit: 100,
    sort_by: 'name',
    sort_order: 'asc'
  })

  // Reset form when dialog opens/closes
  useEffect(() => {
    if (!open) {
      setSelectedApi(null)
      setSelectedPermissions([])
      setPermissionSearchQuery("")
    }
  }, [open])

  const handleApiSelect = (api: Api) => {
    setSelectedApi(api)
    setSelectedPermissions([])
    setApiSearchOpen(false)
  }

  const handlePermissionToggle = (permissionId: string) => {
    setSelectedPermissions(prev =>
      prev.includes(permissionId)
        ? prev.filter(id => id !== permissionId)
        : [...prev, permissionId]
    )
  }

  const handleSelectAllPermissions = () => {
    if (!permissionsData?.rows) return
    
    const allPermissionIds = permissionsData.rows.map(p => p.permission_id)
    if (selectedPermissions.length === allPermissionIds.length) {
      setSelectedPermissions([])
    } else {
      setSelectedPermissions(allPermissionIds)
    }
  }

  // A second click while the request is in flight is ignored (UIX-226).
  const apiLabelId = useId()

  const handleSubmit = useSubmitOnce(async () => {
    if (!selectedApi) {
      showError(t("clients.addApi.selectApiError"))
      return
    }

    try {
      // Add the API to the client
      await addClientApisMutation.mutateAsync({
        clientId,
        data: {
          api_ids: [selectedApi.api_id]
        }
      })

      // If permissions are selected, add them to the client API
      if (selectedPermissions.length > 0) {
        await addClientApiPermissionsMutation.mutateAsync({
          clientId,
          apiId: selectedApi.api_id,
          data: {
            permission_ids: selectedPermissions
          }
        })
      }

      const message = selectedPermissions.length > 0
        ? t("clients.addApi.addedWithPermissions", { name: selectedApi.display_name, count: selectedPermissions.length })
        : t("clients.addApi.added", { name: selectedApi.display_name })

      showSuccess(message)
      onOpenChange(false)
    } catch (error) {
      showError(error)
    }
  })

  const isLoading = addClientApisMutation.isPending || addClientApiPermissionsMutation.isPending

  // Filter permissions based on search query
  const filteredPermissions = permissionsData?.rows.filter(permission =>
    permission.name.toLowerCase().includes(permissionSearchQuery.toLowerCase()) ||
    permission.description.toLowerCase().includes(permissionSearchQuery.toLowerCase())
  ) || []

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-2xl max-h-[90vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{t("clients.addApi.title")}</DialogTitle>
          <DialogDescription>
            {t("clients.addApi.description")}
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-6 py-4">
          {/* API Selection */}
          <div className="space-y-2">
            <Label id={apiLabelId}>
              <Trans i18nKey="clients.addApi.selectApiLabel" components={{ req: <span className="text-destructive" /> }} />
            </Label>
            <Popover open={apiSearchOpen} onOpenChange={setApiSearchOpen}>
              <PopoverTrigger asChild>
                <Button
                  variant="outline"
                  role="combobox"
                  aria-labelledby={apiLabelId}
                  aria-expanded={apiSearchOpen}
                  className="w-full justify-between"
                  disabled={isLoading}
                >
                  <span className={selectedApi ? "" : "text-muted-foreground"}>
                    {selectedApi ? selectedApi.display_name : t("clients.addApi.selectApiPlaceholder")}
                  </span>
                  <Search className="h-4 w-4 opacity-50" />
                </Button>
              </PopoverTrigger>
              <PopoverContent className="w-full p-0" align="start">
                <Command>
                  <CommandInput placeholder={t("clients.addApi.searchApis")} />
                  <CommandList>
                    {!isLoadingApis && <CommandEmpty>{t("clients.addApi.noApis")}</CommandEmpty>}
                    <CommandGroup>
                      {apisData?.rows?.map((api) => (
                        <CommandItem
                          key={api.api_id}
                          value={api.api_id}
                          onSelect={() => handleApiSelect(api)}
                        >
                          <div className="flex flex-col">
                            <span className="font-medium">{api.display_name}</span>
                            <span className="text-xs text-muted-foreground">{api.name}</span>
                          </div>
                        </CommandItem>
                      ))}
                    </CommandGroup>
                  </CommandList>
                  {/* Outside the listbox, which may only hold options (UIX-111). */}
                  {isLoadingApis && (
                    <ListSkeleton rows={3} label={t("clients.addApi.loadingApis")} className="p-2" />
                  )}
                </Command>
              </PopoverContent>
            </Popover>
          </div>

          {/* Permissions Selection */}
          {selectedApi && (
            <div className="space-y-3">
              <div className="flex items-center justify-between">
                <Label>{t("clients.addApi.selectPermissions")}</Label>
                {permissionsData && permissionsData.rows.length > 0 && (
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    onClick={handleSelectAllPermissions}
                    className="h-7 text-xs"
                  >
                    {selectedPermissions.length === permissionsData.rows.length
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
                  value={permissionSearchQuery}
                  onChange={(e) => setPermissionSearchQuery(e.target.value)}
                  className="pl-8"
                />
              </div>

              {/* Permissions List */}
              <div className="border rounded-lg max-h-[300px] overflow-y-auto">
                {isLoadingPermissions && (
                  <ListSkeleton rows={3} label={t("clients.addApi.loadingPermissions")} className="p-3" />
                )}

                {!isLoadingPermissions && filteredPermissions.length === 0 && (
                  <div className="text-center py-8 text-muted-foreground text-sm">
                    {permissionSearchQuery
                      ? t("clients.addApi.noPermissionMatch")
                      : t("clients.addApi.noPermissions")}
                  </div>
                )}

                {!isLoadingPermissions && filteredPermissions.length > 0 && (
                  <div className="divide-y">
                    {filteredPermissions.map((permission) => (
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

              {selectedPermissions.length > 0 && (
                <p className="text-sm text-muted-foreground">
                  {t("clients.addApi.permissionsSelected", { count: selectedPermissions.length })}
                </p>
              )}
            </div>
          )}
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
            disabled={!selectedApi || isLoading}
            className="gap-2"
          >
            {isLoading ? (
              <>{t("common.actions.adding")}</>
            ) : (
              <>
                <Plus className="h-4 w-4" />
                {t("clients.apis.addApi")}
              </>
            )}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}


