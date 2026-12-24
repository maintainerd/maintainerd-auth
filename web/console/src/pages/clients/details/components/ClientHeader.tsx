import { useState } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { AppWindow, CalendarDays, Edit, Globe, KeyRound, MoreVertical, Palette, ShieldCheck, Trash2, Play, Pause } from "lucide-react"
import {
  Button,
  Badge,
  DropdownMenu,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@maintainerd/maintainerd-ui"
import { DropdownMenuContent } from "@/components/dropdown-menu"
import { ConfirmationDialog, DeleteConfirmationDialog } from "@/components/dialog"
import { DetailHeaderCard, StatusBadge, type DetailAttribute } from "@/components/details"
import { DcrBadge, SystemBadge } from "@/components/badges"
import { useDeleteClient, useUpdateClientStatus } from "@/hooks/useClients"
import { useBrandings } from "@/hooks/useBranding"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import { EMPTY_VALUE, formatDateTime } from "@/lib/format"
import type { ClientResponse, ClientStatus, ClientType } from "@/services/api/clients/types"
import { useStatusLabel } from "@/components/badges"

interface ClientHeaderProps {
  client: ClientResponse
  clientId: string
}

const CLIENT_TYPE_LABEL_KEYS: Record<string, `clients.columns.types.${ClientType}`> = {
  traditional: "clients.columns.types.traditional",
  mobile: "clients.columns.types.mobile",
  spa: "clients.columns.types.spa",
  m2m: "clients.columns.types.m2m",
}

type StatusActionKey = "activate" | "deactivate"

export function ClientHeader({ client, clientId }: ClientHeaderProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError } = useToast()
  const statusLabel = useStatusLabel()
  const deleteClientMutation = useDeleteClient()
  // Only what the caller's role can do is offered; the server refuses the rest (UIX-233).
  const mayUpdate = useCan("client:update")
  const mayDelete = useCan("client:delete")
  const updateStatusMutation = useUpdateClientStatus()
  const { data: brandings } = useBrandings()
  const [showDeleteDialog, setShowDeleteDialog] = useState(false)
  const [statusAction, setStatusAction] = useState<{ status: ClientStatus; key: StatusActionKey } | null>(null)

  const branding = client.branding_id
    ? brandings?.find((b) => b.branding_id === client.branding_id)
    : undefined

  const handleDelete = async () => {
    try {
      await deleteClientMutation.mutateAsync(clientId)
      showSuccess(t("clients.actions.delete.success"))
      navigate(`/clients`)
    } catch (error) {
      showError(error)
    }
  }

  const handleStatusChange = async () => {
    if (!statusAction) return
    try {
      await updateStatusMutation.mutateAsync({ clientId, data: { status: statusAction.status } })
      showSuccess(t("clients.actions.statusUpdated", { status: statusLabel(statusAction.status) }))
    } catch (error) {
      showError(error)
    } finally {
      setStatusAction(null)
    }
  }

  // Availability mirrors the backend rules: system clients can't change status or
  // be deleted; the default client also can't be deactivated or deleted.
  const isActive = client.status === "active"
  const canActivate = mayUpdate && !client.is_system && !isActive
  const canDeactivate = mayUpdate && !client.is_system && isActive && !client.is_default
  const canDelete = mayDelete && !client.is_system && !client.is_default
  const hasMenu = canActivate || canDeactivate || canDelete

  const attributes: DetailAttribute[] = [
    {
      icon: KeyRound,
      label: t("clients.header.clientUuid"),
      value: <span className="font-mono text-xs">{client.client_id}</span>,
    },
    {
      icon: AppWindow,
      label: t("clients.header.clientType"),
      value: CLIENT_TYPE_LABEL_KEYS[client.client_type] ? t(CLIENT_TYPE_LABEL_KEYS[client.client_type]) : client.client_type,
    },
    {
      icon: Globe,
      label: t("clients.header.domain"),
      value: client.domain ? (
        <span className="font-mono text-xs break-all">{client.domain}</span>
      ) : (
        <span className="text-muted-foreground">{EMPTY_VALUE}</span>
      ),
    },
    {
      icon: Palette,
      label: t("clients.header.branding"),
      value: branding?.name ?? (client.branding_id ? EMPTY_VALUE : t("clients.header.tenantBranding")),
    },
    {
      icon: ShieldCheck,
      label: t("clients.header.allowRegistration"),
      value: client.allow_registration !== false ? t("clients.configValue.enabled") : t("clients.configValue.disabled"),
    },
    {
      icon: CalendarDays,
      label: t("clients.header.created"),
      value: formatDateTime(client.created_at, "date"),
    },
    {
      icon: CalendarDays,
      label: t("clients.header.lastUpdated"),
      value: formatDateTime(client.updated_at, "date"),
    },
  ]

  return (
    <>
      <DetailHeaderCard
        leading={
          <div className="flex size-14 shrink-0 items-center justify-center rounded-xl bg-muted text-muted-foreground">
            <AppWindow className="size-6" />
          </div>
        }
        title={client.display_name}
        badge={
          <div className="flex items-center gap-2">
            <StatusBadge status={client.status} />
            <SystemBadge isSystem={client.is_system} />
            <DcrBadge registeredVia={client.registered_via} />
            {client.is_default && (
              <Badge variant="outline" className="text-xs">
                {t("common.labels.default")}
              </Badge>
            )}
          </div>
        }
        subtitle={<span className="font-mono text-xs text-muted-foreground">{client.name}</span>}
        attributes={attributes}
        actions={
          <>
            {mayUpdate && (
              <Button
                data-md-details-edit-button
                variant="outline"
                size="sm"
                className="h-9 gap-2"
                onClick={() =>
                  navigate(`/clients/${clientId}/edit`, {
                    state: { from: `/clients/${clientId}`, backLabel: t("clients.header.backToDetails") },
                  })
                }
              >
                <Edit className="size-4" />
                {t("clients.header.edit")}
              </Button>
            )}
            {hasMenu && (
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button data-md-details-menu-button variant="outline" size="sm" className="h-9 w-9 p-0">
                    <span className="sr-only">{t("common.actions.openActions")}</span>
                    <MoreVertical className="size-4" />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  {canActivate && (
                    <DropdownMenuItem
                      onClick={() =>
                        setStatusAction({ status: "active", key: "activate" })
                      }
                    >
                      <Play className="mr-2 size-4" />
                      {t("clients.actions.activate.label")}
                    </DropdownMenuItem>
                  )}
                  {canDeactivate && (
                    <DropdownMenuItem
                      onClick={() =>
                        setStatusAction({ status: "inactive", key: "deactivate" })
                      }
                      className="text-destructive focus:text-destructive"
                    >
                      <Pause className="mr-2 size-4" />
                      {t("clients.actions.deactivate.label")}
                    </DropdownMenuItem>
                  )}
                  {canDelete && (
                    <>
                      <DropdownMenuSeparator />
                      <DropdownMenuItem
                        onClick={() => setShowDeleteDialog(true)}
                        className="text-destructive focus:text-destructive"
                      >
                        <Trash2 className="mr-2 size-4" />
                        {t("clients.actions.delete.label")}
                      </DropdownMenuItem>
                    </>
                  )}
                </DropdownMenuContent>
              </DropdownMenu>
            )}
          </>
        }
      />

      <ConfirmationDialog
        open={!!statusAction}
        onOpenChange={(open) => { if (!open) setStatusAction(null) }}
        onConfirm={handleStatusChange}
        title={statusAction ? t(`clients.actions.${statusAction.key}.label`) : ""}
        description={statusAction ? t(`clients.actions.${statusAction.key}.description`) : ""}
        variant={statusAction?.status === "inactive" ? "destructive" : "default"}
        confirmText={statusAction?.status === "active" ? t("clients.actions.activate.confirm") : t("clients.actions.deactivate.confirm")}
        isLoading={updateStatusMutation.isPending}
      />

      <DeleteConfirmationDialog
        open={showDeleteDialog}
        onOpenChange={setShowDeleteDialog}
        onConfirm={handleDelete}
        title={t("clients.actions.delete.label")}
        description={t("clients.actions.delete.description")}
        itemName={client.name}
        isDeleting={deleteClientMutation.isPending}
      />
    </>
  )
}
