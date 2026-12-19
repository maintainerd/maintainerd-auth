import { useState } from "react"
import { useNavigate, useParams } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { formatDateTime } from "@/lib/format"
import { Building2, Eye, Link2, Unlink, Settings, Check } from "lucide-react"
import { Badge, Button, Switch, Input } from "@maintainerd/maintainerd-ui"
import { InformationCard } from "@/components/card"
import { EmptyState, StatusBadge } from "@/components/details"
import { RowActions, type RowActionItem } from "@/components/data-table"
import { SystemBadge } from "@/components/badges"
import { PROVIDER_LABELS, ProviderLogo } from "@/components/provider-config"
import { useRemoveClientIdentityProvider, useUpdateClientIdentityProvider } from "@/hooks/useClients"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import type { ClientResponse, ClientIdentityProviderConnection } from "@/services/api/clients/types"
import { ConnectProviderDialog } from "./ConnectProviderDialog"

const formatTimestamp = (value: string) => formatDateTime(value, "dateTimeSeconds")

interface ClientIdentityProvidersProps {
  client: ClientResponse
}

export function ClientIdentityProviders({ client }: ClientIdentityProvidersProps) {
  const { t } = useTranslation()
  const { clientId } = useParams<{ clientId: string }>()
  const navigate = useNavigate()
  // Only what the caller's role can do is offered; the server refuses the rest (UIX-233).
  const canConnect = useCan("client:identity_provider:create")
  const canEdit = useCan("client:identity_provider:update")
  const canDisconnect = useCan("client:identity_provider:delete")
  const { showSuccess, showError } = useToast()
  const removeConnectionMutation = useRemoveClientIdentityProvider()
  const updateConnectionMutation = useUpdateClientIdentityProvider()
  const [connectDialogOpen, setConnectDialogOpen] = useState(false)
  const [editingId, setEditingId] = useState<string | null>(null)

  const connections = [...(client.connections ?? [])].sort((a, b) => a.display_order - b.display_order)
  const connectedProviderIds = connections.map((connection) => connection.identity_provider.identity_provider_id)

  const disconnectProvider = async (connection: ClientIdentityProviderConnection) => {
    if (!clientId) return

    try {
      await removeConnectionMutation.mutateAsync({
        clientId,
        connectionId: connection.client_identity_provider_id,
      })
      showSuccess(t("clients.identityProviders.disconnected", { provider: connection.identity_provider.display_name, client: client.display_name }))
    } catch (error) {
      showError(error)
    }
  }

  const toggleEdit = (id: string) => {
    setEditingId(editingId === id ? null : id)
  }

  const updateConnection = async (connection: ClientIdentityProviderConnection, data: { is_default?: boolean; enabled?: boolean; display_order?: number; allow_token_exchange?: boolean }) => {
    if (!clientId) return
    try {
      await updateConnectionMutation.mutateAsync({
        clientId,
        connectionId: connection.client_identity_provider_id,
        data,
      })
      showSuccess(t("clients.identityProviders.connectionUpdated"))
    } catch (error) {
      showError(error)
    }
  }

  return (
    <InformationCard
      title={t("clients.identityProviders.title")}
      description={t("clients.identityProviders.description")}
      icon={Building2}
      action={
        canConnect ? (
          <Button onClick={() => setConnectDialogOpen(true)} size="sm">
            <Link2 className="mr-2 size-4" />
            {t("clients.identityProviders.connect")}
          </Button>
        ) : undefined
      }
    >
      <div className="space-y-4">
        {connections.length === 0 ? (
          <EmptyState
            icon={Building2}
            title={t("clients.identityProviders.emptyTitle")}
            description={t("clients.identityProviders.emptyDescription")}
          />
        ) : (
          connections.map((connection) => {
            const provider = connection.identity_provider
            const actions: RowActionItem[] = [
              {
                key: "view",
                label: t("clients.identityProviders.viewProvider"),
                icon: Eye,
                onSelect: () => navigate(`/providers/identity/${provider.identity_provider_id}`),
              },
              ...(canEdit
                ? [
                    {
                      key: "edit",
                      label: editingId === connection.client_identity_provider_id ? t("clients.identityProviders.done") : t("clients.identityProviders.editConnection"),
                      icon: editingId === connection.client_identity_provider_id ? Check : Settings,
                      onSelect: () => toggleEdit(connection.client_identity_provider_id),
                    } satisfies RowActionItem,
                  ]
                : []),
            ]

            if (canDisconnect && !provider.is_system) {
              actions.push({
                key: "disconnect",
                label: t("clients.identityProviders.disconnect"),
                icon: Unlink,
                destructive: true,
                onSelect: () => disconnectProvider(connection),
                confirm: {
                  title: t("clients.identityProviders.disconnectTitle"),
                  description: t("clients.identityProviders.disconnectDescription", { name: provider.display_name }),
                  destructive: true,
                  itemName: provider.name,
                  confirmText: t("clients.identityProviders.disconnect"),
                },
              })
            }

            return (
              <div data-md-listing-item key={connection.client_identity_provider_id} className="rounded-lg border p-4">
                <div className="flex items-start justify-between gap-3">
                  <div className="flex min-w-0 items-start gap-3">
                    <ProviderLogo provider={provider.provider} className="size-10" />
                    <div className="min-w-0 space-y-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="text-sm font-semibold">{provider.display_name}</span>
                        <Badge variant="secondary" className="text-xs">
                          {PROVIDER_LABELS[provider.provider] ?? provider.provider}
                        </Badge>
                        <StatusBadge status={provider.status} />
                        <SystemBadge isSystem={provider.is_system} />
                        {connection.is_default && (
                          <Badge variant="outline" className="text-xs">
                            {t("common.labels.default")}
                          </Badge>
                        )}
                        {!connection.enabled && (
                          <Badge variant="outline" className="text-xs">
                            {t("clients.configValue.disabled")}
                          </Badge>
                        )}
                      </div>
                      <p className="text-sm text-muted-foreground">{provider.name}</p>
                      <p className="break-all font-mono text-xs text-muted-foreground">{provider.identifier}</p>
                    </div>
                  </div>
                  <RowActions items={actions} />
                </div>

                <div className="mt-4 grid gap-3 border-t pt-4 text-xs text-muted-foreground md:grid-cols-3">
                  <div>
                    <span className="font-medium">{t("clients.identityProviders.connectionUuid")}</span>
                    <p className="break-all font-mono">{connection.client_identity_provider_id}</p>
                  </div>
                  <div>
                    <span className="font-medium">{t("clients.identityProviders.displayOrder")}</span>
                    <p>{connection.display_order}</p>
                  </div>
                  <div>
                    <span className="font-medium">{t("clients.identityProviders.connected")}</span>
                    <p>{formatTimestamp(connection.created_at)}</p>
                  </div>
                </div>

                {canEdit && editingId === connection.client_identity_provider_id && (
                  <div className="mt-3 border-t pt-3 space-y-2">
                    <div className="flex items-center justify-between">
                      <span id={`${connection.client_identity_provider_id}-default`} className="text-xs font-medium">{t("common.labels.default")}</span>
                      <Switch
                        aria-labelledby={`${connection.client_identity_provider_id}-default`}
                        checked={connection.is_default}
                        onCheckedChange={(v) => updateConnection(connection, { is_default: v })}
                      />
                    </div>
                    <div className="flex items-center justify-between">
                      <span id={`${connection.client_identity_provider_id}-enabled`} className="text-xs font-medium">{t("clients.configValue.enabled")}</span>
                      <Switch
                        aria-labelledby={`${connection.client_identity_provider_id}-enabled`}
                        checked={connection.enabled}
                        onCheckedChange={(v) => updateConnection(connection, { enabled: v })}
                      />
                    </div>
                    {!connection.identity_provider.is_system && (
                      <div className="flex items-center justify-between">
                        <span id={`${connection.client_identity_provider_id}-exchange`} className="text-xs font-medium" title={t("clients.identityProviders.tokenExchangeHint")}>{t("clients.identityProviders.tokenExchange")}</span>
                        <Switch
                          aria-labelledby={`${connection.client_identity_provider_id}-exchange`}
                          checked={!!connection.allow_token_exchange}
                          onCheckedChange={(v) => updateConnection(connection, { allow_token_exchange: v })}
                        />
                      </div>
                    )}
                    <div className="flex items-center justify-between">
                      <span id={`${connection.client_identity_provider_id}-order`} className="text-xs font-medium">{t("clients.identityProviders.displayOrderEdit")}</span>
                      <Input
                        aria-labelledby={`${connection.client_identity_provider_id}-order`}
                        type="number"
                        className="w-20 h-7 text-xs"
                        defaultValue={connection.display_order}
                        onBlur={(e) => {
                          const v = parseInt(e.target.value, 10)
                          if (!isNaN(v)) updateConnection(connection, { display_order: v })
                        }}
                      />
                    </div>
                  </div>
                )}
              </div>
            )
          })
        )}
      </div>

      <ConnectProviderDialog
        open={connectDialogOpen}
        onOpenChange={setConnectDialogOpen}
        clientId={client.client_id}
        clientName={client.display_name}
        existingProviderIds={connectedProviderIds}
      />
    </InformationCard>
  )
}
