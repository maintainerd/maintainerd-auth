import { useEffect, useMemo, useState } from "react"
import { Building2, Link2, Search } from "lucide-react"
import { useTranslation } from "react-i18next"
import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Input,
  Label,
  ListSkeleton,
} from "@maintainerd/maintainerd-ui"
import { PROVIDER_LABELS } from "@/components/provider-config"
import { SelectableOptionRow } from "@/components/inputs"
import { useAddClientIdentityProvider } from "@/hooks/useClients"
import { useDebouncedSearch } from "@/hooks/useDebouncedSearch"
import { useIdentityProviders } from "@/hooks/useIdentityProviders"
import { useSubmitOnce } from "@/hooks/useSubmitOnce"
import { useToast } from "@/hooks/useToast"
import type { IdentityProvider } from "@/services/api/identity-providers/types"

/** One page is all the picker fetches; the search narrows it on the server. */
const PAGE_LIMIT = 100

interface ConnectProviderDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  clientId: string
  clientName: string
  existingProviderIds: string[]
}

export function ConnectProviderDialog({
  open,
  onOpenChange,
  clientId,
  clientName,
  existingProviderIds,
}: ConnectProviderDialogProps) {
  const { t } = useTranslation()
  const [selectedProviderIds, setSelectedProviderIds] = useState<string[]>([])
  const { showSuccess, showError } = useToast()
  const addConnectionMutation = useAddClientIdentityProvider()

  // The search is sent to the server (`search` matches name, display name or
  // identifier), not applied to the first page: filtering 100 loaded rows in the
  // browser made provider 101 and later impossible to connect (UIX-225).
  const { searchInput, debouncedValue: searchQuery, handleSearchChange, handleKeyDown, setSearchValue } =
    useDebouncedSearch()

  const { data: providersData, isLoading, isPlaceholderData } = useIdentityProviders({
    page: 1,
    limit: PAGE_LIMIT,
    sort_by: "display_name",
    sort_order: "asc",
    search: searchQuery || undefined,
  })
  // The rows still answer the previous search: Select All would take rows the
  // caller has just filtered out (UIX-324).
  const isListStale = searchInput !== searchQuery || isPlaceholderData

  useEffect(() => {
    if (!open) {
      setSearchValue("")
      setSelectedProviderIds([])
    }
  }, [open, setSearchValue])

  const availableProviders = useMemo(() => {
    const existing = new Set(existingProviderIds)
    return (providersData?.rows ?? []).filter((provider) => !existing.has(provider.identity_provider_id))
  }, [existingProviderIds, providersData?.rows])
  const hasMoreMatches = (providersData?.total ?? 0) > (providersData?.rows.length ?? 0)

  const availableProviderIds = availableProviders.map((provider) => provider.identity_provider_id)
  const isSubmitting = addConnectionMutation.isPending

  const toggleProvider = (providerId: string) => {
    setSelectedProviderIds((prev) =>
      prev.includes(providerId) ? prev.filter((id) => id !== providerId) : [...prev, providerId],
    )
  }

  const toggleAll = () => {
    setSelectedProviderIds((prev) =>
      prev.length === availableProviderIds.length ? [] : availableProviderIds,
    )
  }

  const describeProvider = (provider: IdentityProvider) => {
    const parts = [
      provider.name,
      PROVIDER_LABELS[provider.provider] ?? provider.provider,
      provider.provider_type,
    ].filter(Boolean)

    return parts.join(" · ")
  }

  // A second click while the request is in flight is ignored (UIX-226).
  const handleSubmit = useSubmitOnce(async () => {
    if (selectedProviderIds.length === 0) {
      showError(t("clients.connectProvider.selectAtLeastOne"))
      return
    }

    try {
      await Promise.all(
        selectedProviderIds.map((providerId, index) =>
          addConnectionMutation.mutateAsync({
            clientId,
            data: {
              identity_provider_id: providerId,
              is_default: existingProviderIds.length === 0 && index === 0,
              enabled: true,
              display_order: existingProviderIds.length + index,
            },
          }),
        ),
      )
      showSuccess(t("clients.connectProvider.connected", { count: selectedProviderIds.length, name: clientName }))
      onOpenChange(false)
    } catch (error) {
      showError(error)
    }
  })

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[90vh] max-w-2xl overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{t("clients.connectProvider.title")}</DialogTitle>
          <DialogDescription>
            {t("clients.connectProvider.description")}
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-4 py-4">
          <div className="space-y-3">
            <div className="flex items-center justify-between">
              <Label>{t("clients.connectProvider.selectLabel")}</Label>
              {availableProviderIds.length > 0 && (
                <Button type="button" variant="ghost" size="sm" onClick={toggleAll} disabled={isListStale} className="h-7 text-xs">
                  {selectedProviderIds.length === availableProviderIds.length ? t("clients.assignRoles.deselectAll") : t("clients.assignRoles.selectAll")}
                </Button>
              )}
            </div>

            <div className="relative">
              <Search className="absolute left-2 top-2.5 size-4 text-muted-foreground" />
              <Input
                placeholder={t("clients.connectProvider.searchPlaceholder")}
                value={searchInput}
                onChange={(event) => handleSearchChange(event.target.value)}
                onKeyDown={handleKeyDown}
                className="pl-8"
              />
            </div>
          </div>

          <div className="max-h-[400px] overflow-y-auto rounded-md border divide-y">
            {isLoading ? (
              <ListSkeleton rows={3} label={t("clients.connectProvider.loading")} className="p-3" />
            ) : availableProviders.length === 0 ? (
              <div className="flex flex-col items-center gap-2 p-8 text-center text-sm text-muted-foreground">
                <Building2 className="size-5" />
                {searchQuery ? t("clients.connectProvider.noMatch") : t("clients.connectProvider.allConnected")}
              </div>
            ) : (
              availableProviders.map((provider) => (
                <SelectableOptionRow
                  key={provider.identity_provider_id}
                  selected={selectedProviderIds.includes(provider.identity_provider_id)}
                  onToggle={() => toggleProvider(provider.identity_provider_id)}
                  title={provider.display_name}
                  description={describeProvider(provider)}
                  disabled={isSubmitting}
                />
              ))
            )}
          </div>

          {!isLoading && hasMoreMatches && (
            <p className="text-xs text-muted-foreground">
              {t("clients.connectProvider.moreMatches", { shown: providersData?.rows.length ?? 0, total: providersData?.total ?? 0 })}
            </p>
          )}

          {selectedProviderIds.length > 0 && (
            <p className="text-sm text-muted-foreground">
              {t("clients.connectProvider.selected", { count: selectedProviderIds.length })}
            </p>
          )}
        </div>

        <DialogFooter>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)} disabled={isSubmitting}>
            {t("common.actions.cancel")}
          </Button>
          <Button onClick={handleSubmit} disabled={selectedProviderIds.length === 0} loading={isSubmitting} loadingText={t("clients.connectProvider.connecting")}>
            <Link2 className="mr-2 size-4" />
            {t("clients.connectProvider.submit")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
