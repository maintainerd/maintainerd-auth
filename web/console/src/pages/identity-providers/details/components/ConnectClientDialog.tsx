import { useEffect, useMemo, useState } from "react"
import { AppWindow, Link2, Search } from "lucide-react"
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
import { useAddClientIdentityProvider, useClients } from "@/hooks/useClients"
import { useDebouncedSearch } from "@/hooks/useDebouncedSearch"
import { useSubmitOnce } from "@/hooks/useSubmitOnce"
import { useToast } from "@/hooks/useToast"
import { SelectableOptionRow } from "@/components/inputs"
import type { Client } from "@/services/api/clients/types"
import { useTranslation } from "react-i18next"
import i18n from "@/i18n"

const CLIENT_TYPE_LABEL_KEYS = {
  traditional: "identityProviders.clients.types.traditional",
  mobile: "identityProviders.clients.types.mobile",
  spa: "identityProviders.clients.types.spa",
  m2m: "identityProviders.clients.types.m2m",
} as const

const clientTypeLabel = (clientType: string) =>
  clientType in CLIENT_TYPE_LABEL_KEYS
    ? i18n.t(CLIENT_TYPE_LABEL_KEYS[clientType as keyof typeof CLIENT_TYPE_LABEL_KEYS])
    : clientType

/** One page is all the picker fetches; the search narrows it on the server. */
const PAGE_LIMIT = 100

interface ConnectClientDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  providerId: string
  providerName: string
  existingClientIds: string[]
}

export function ConnectClientDialog({
  open,
  onOpenChange,
  providerId,
  providerName,
  existingClientIds,
}: ConnectClientDialogProps) {
  const { t } = useTranslation()
  const [selectedClientIds, setSelectedClientIds] = useState<string[]>([])
  const { showSuccess, showError } = useToast()
  const addConnectionMutation = useAddClientIdentityProvider()

  // The search is sent to the server (`search` matches every text column), not
  // applied to the first page: filtering 100 loaded rows in the browser made
  // client 101 and later impossible to connect (UIX-305, as UIX-225).
  const { searchInput, debouncedValue: searchQuery, handleSearchChange, handleKeyDown, setSearchValue } =
    useDebouncedSearch()

  const { data: clientsData, isLoading, isPlaceholderData } = useClients({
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
      setSelectedClientIds([])
    }
  }, [open, setSearchValue])

  const availableClients = useMemo(() => {
    const existing = new Set(existingClientIds)
    return (clientsData?.rows ?? []).filter((client) => !existing.has(client.client_id))
  }, [clientsData?.rows, existingClientIds])
  const hasMoreMatches = (clientsData?.total ?? 0) > (clientsData?.rows.length ?? 0)

  const availableClientIds = availableClients.map((client) => client.client_id)
  const isSubmitting = addConnectionMutation.isPending

  const toggleClient = (clientId: string) => {
    setSelectedClientIds((prev) =>
      prev.includes(clientId) ? prev.filter((id) => id !== clientId) : [...prev, clientId],
    )
  }

  const toggleAll = () => {
    setSelectedClientIds((prev) =>
      prev.length === availableClientIds.length ? [] : availableClientIds,
    )
  }

  const describeClient = (client: Client) => {
    const parts = [
      client.name,
      clientTypeLabel(client.client_type),
      client.domain ?? "",
    ].filter(Boolean)

    return parts.join(" · ")
  }

  // A second click while the request is in flight is ignored (UIX-296).
  const handleSubmit = useSubmitOnce(async () => {
    if (selectedClientIds.length === 0) {
      showError(t("identityProviders.connectClient.selectError"))
      return
    }

    try {
      await Promise.all(
        selectedClientIds.map((clientId) =>
          addConnectionMutation.mutateAsync({
            clientId,
            data: {
              identity_provider_id: providerId,
              is_default: false,
              enabled: true,
              display_order: 0,
            },
          }),
        ),
      )
      showSuccess(
        t("identityProviders.connectClient.success", { count: selectedClientIds.length, provider: providerName }),
      )
      onOpenChange(false)
    } catch (error) {
      showError(error)
    }
  })

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[90vh] max-w-2xl overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{t("identityProviders.clients.connect")}</DialogTitle>
          <DialogDescription>
            {t("identityProviders.connectClient.description", { provider: providerName })}
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-4 py-4">
          <div className="space-y-3">
            <div className="flex items-center justify-between">
              <Label>{t("identityProviders.connectClient.selectLabel")}</Label>
              {availableClientIds.length > 0 && (
                <Button type="button" variant="ghost" size="sm" onClick={toggleAll} disabled={isListStale} className="h-7 text-xs">
                  {selectedClientIds.length === availableClientIds.length ? t("identityProviders.connectClient.deselectAll") : t("identityProviders.connectClient.selectAll")}
                </Button>
              )}
            </div>

            <div className="relative">
              <Search className="absolute left-2 top-2.5 size-4 text-muted-foreground" />
              <Input
                placeholder={t("identityProviders.connectClient.searchPlaceholder")}
                value={searchInput}
                onChange={(event) => handleSearchChange(event.target.value)}
                onKeyDown={handleKeyDown}
                className="pl-8"
              />
            </div>
          </div>

          <div className="max-h-[400px] overflow-y-auto rounded-md border divide-y">
            {isLoading ? (
              <ListSkeleton rows={3} label={t("identityProviders.connectClient.loading")} className="p-3" />
            ) : availableClients.length === 0 ? (
              <div className="flex flex-col items-center gap-2 p-8 text-center text-sm text-muted-foreground">
                <AppWindow className="size-5" />
                {searchQuery ? t("identityProviders.connectClient.noResults") : t("identityProviders.connectClient.allConnected")}
              </div>
            ) : (
              availableClients.map((client) => (
                <SelectableOptionRow
                  key={client.client_id}
                  selected={selectedClientIds.includes(client.client_id)}
                  onToggle={() => toggleClient(client.client_id)}
                  title={client.display_name}
                  description={describeClient(client)}
                  disabled={isSubmitting}
                />
              ))
            )}
          </div>

          {!isLoading && hasMoreMatches && (
            <p className="text-xs text-muted-foreground">
              {t("identityProviders.connectClient.moreMatches", { shown: clientsData?.rows.length ?? 0, total: clientsData?.total ?? 0 })}
            </p>
          )}

          {selectedClientIds.length > 0 && (
            <p className="text-sm text-muted-foreground">
              {t("identityProviders.connectClient.selected", { count: selectedClientIds.length })}
            </p>
          )}
        </div>

        <DialogFooter>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)} disabled={isSubmitting}>
            {t("common.actions.cancel")}
          </Button>
          <Button onClick={handleSubmit} disabled={selectedClientIds.length === 0} loading={isSubmitting} loadingText={t("identityProviders.connectClient.connecting")}>
            <Link2 className="mr-2 size-4" />
            {t("identityProviders.connectClient.submit")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
