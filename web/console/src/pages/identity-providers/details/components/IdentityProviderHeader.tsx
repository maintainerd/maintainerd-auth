import { useState } from "react"
import { useNavigate } from "react-router-dom"
import { Edit, Trash2, MoreVertical, KeyRound, Building2, CalendarDays, Globe2, Play, Pause } from "lucide-react"
import {
  Button,
  DropdownMenu,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@maintainerd/maintainerd-ui"
import { DropdownMenuContent } from "@/components/dropdown-menu"
import { ConfirmationDialog, DeleteConfirmationDialog } from "@/components/dialog"
import { DetailHeaderCard, StatusBadge, type DetailAttribute } from "@/components/details"
import { SystemBadge } from "@/components/badges"
import { ProviderLogo } from "@/components/provider-config"
import { useDeleteIdentityProvider, useUpdateIdentityProviderStatus } from "@/hooks/useIdentityProviders"
import { useCan, useCanAccess } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import { formatDateTime } from "@/lib/format"
import { useTranslation } from "react-i18next"
import { getProviderDisplayName } from "../utils"
import type { IdentityProviderDetail, IdentityProviderStatus } from "@/services/api/identity-providers/types"
import { useStatusLabel } from "@/components/badges"

interface IdentityProviderHeaderProps {
  provider: IdentityProviderDetail
  providerId: string
}

export function IdentityProviderHeader({ provider, providerId }: IdentityProviderHeaderProps) {
  const navigate = useNavigate()
  const { t } = useTranslation()
  const { showSuccess, showError } = useToast()
  const statusLabel = useStatusLabel()
  const deleteProviderMutation = useDeleteIdentityProvider()
  const updateStatusMutation = useUpdateIdentityProviderStatus()
  const [showDeleteDialog, setShowDeleteDialog] = useState(false)
  const [statusAction, setStatusAction] = useState<IdentityProviderStatus | null>(null)
  // The header offers only what the caller's role can do; the server refuses the rest (UIX-298).
  const mayEdit = useCanAccess()(`/providers/identity/${providerId}/edit`)
  const mayUpdate = useCan("idp:update")
  const mayDelete = useCan("idp:delete")

  const handleDelete = async () => {
    try {
      await deleteProviderMutation.mutateAsync(providerId)
      showSuccess(t("identityProviders.actions.deleted"))
      navigate(`/providers/identity`)
    } catch (error) {
      showError(error)
    }
  }

  const handleStatusChange = async () => {
    if (!statusAction) return
    try {
      await updateStatusMutation.mutateAsync({ identityProviderId: providerId, data: { status: statusAction } })
      showSuccess(t("identityProviders.actions.statusUpdated", { status: statusLabel(statusAction) }))
    } catch (error) {
      showError(error)
    } finally {
      setStatusAction(null)
    }
  }

  // Availability mirrors the backend rules and the listing (IdentityProviderActions):
  // system providers can't change status or be deleted; the default provider also
  // can't be deactivated or deleted.
  const isActive = provider.status === "active"
  const canActivate = mayUpdate && !provider.is_system && !isActive
  const canDeactivate = mayUpdate && !provider.is_system && isActive && !provider.is_default
  const canDelete = mayDelete && !provider.is_system && !provider.is_default
  const hasMenu = canActivate || canDeactivate || canDelete

  const providerLabel = getProviderDisplayName(provider.provider, provider.is_system)

  const attributes: DetailAttribute[] = [
    {
      icon: KeyRound,
      label: t("identityProviders.header.systemName"),
      value: <span className="font-mono text-xs">{provider.name}</span>,
    },
    {
      icon: KeyRound,
      label: t("identityProviders.header.identifier"),
      value: <span className="font-mono text-xs">{provider.identifier}</span>,
    },
    {
      icon: Building2,
      label: t("identityProviders.header.providerType"),
      value: providerLabel,
    },
    {
      icon: Globe2,
      label: t("identityProviders.header.issuer"),
      value: provider.issuer ? (
        <span className="break-all font-mono text-xs">{provider.issuer}</span>
      ) : (
        <span className="text-muted-foreground">{t("identityProviders.header.builtIn")}</span>
      ),
    },
    {
      icon: CalendarDays,
      label: t("identityProviders.columns.created"),
      value: formatDateTime(provider.created_at, "date"),
    },
    {
      icon: CalendarDays,
      label: t("identityProviders.header.lastUpdated"),
      value: formatDateTime(provider.updated_at, "date"),
    },
  ]

  return (
    <>
      <DetailHeaderCard
        leading={<ProviderLogo provider={provider.provider} className="size-14" iconClassName="size-6" />}
        title={provider.display_name}
        badge={
          <div className="flex items-center gap-2">
            <StatusBadge status={provider.status} />
            <SystemBadge isSystem={provider.is_system} />
          </div>
        }
        subtitle={<span className="text-sm font-medium text-muted-foreground">{providerLabel}</span>}
        attributes={attributes}
        actions={
          <>
            {mayEdit && (
              <Button
                data-md-details-edit-button
                variant="outline"
                size="sm"
                className="h-9 gap-2"
                onClick={() =>
                  navigate(`/providers/identity/${providerId}/edit`, {
                    state: { from: `/providers/identity/${providerId}`, backLabel: t("identityProviders.header.backToDetails") },
                  })
                }
              >
                <Edit className="size-4" />
                {t("identityProviders.header.edit")}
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
                      onClick={() => setStatusAction("active")}
                    >
                      <Play className="mr-2 size-4" />
                      {t("identityProviders.actions.activate")}
                    </DropdownMenuItem>
                  )}
                  {canDeactivate && (
                    <DropdownMenuItem
                      onClick={() => setStatusAction("inactive")}
                      className="text-destructive focus:text-destructive"
                    >
                      <Pause className="mr-2 size-4" />
                      {t("identityProviders.actions.deactivate")}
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
                        {t("identityProviders.actions.delete")}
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
        title={statusAction === "active"
          ? t("identityProviders.actions.activateTitle")
          : statusAction === "inactive" ? t("identityProviders.actions.deactivateTitle") : ""}
        description={statusAction === "active"
          ? t("identityProviders.actions.activateDescription")
          : statusAction === "inactive" ? t("identityProviders.actions.deactivateDescription") : ""}
        variant={statusAction === "inactive" ? "destructive" : "default"}
        confirmText={statusAction === "active" ? t("identityProviders.actions.activateConfirm") : t("identityProviders.actions.deactivateConfirm")}
        isLoading={updateStatusMutation.isPending}
      />

      <DeleteConfirmationDialog
        open={showDeleteDialog}
        onOpenChange={setShowDeleteDialog}
        onConfirm={handleDelete}
        title={t("identityProviders.actions.deleteTitle")}
        description={t("identityProviders.actions.deleteDescription")}
        itemName={provider.name}
        isDeleting={deleteProviderMutation.isPending}
      />
    </>
  )
}
