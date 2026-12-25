import { useNavigate } from "react-router-dom"
import { Eye, Edit, Trash2, Play, Pause } from "lucide-react"
import { RowActions, type RowActionItem } from "@/components/data-table"
import { useDeleteIdentityProvider, useUpdateIdentityProviderStatus } from "@/hooks/useIdentityProviders"
import { useCan, useCanAccess } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import type { IdentityProvider, IdentityProviderStatus } from "@/services/api/identity-providers/types"
import { useTranslation } from "react-i18next"
import { useStatusLabel } from "@/components/badges"

interface IdentityProviderActionsProps {
  provider: IdentityProvider
}

export function IdentityProviderActions({ provider }: IdentityProviderActionsProps) {
  const navigate = useNavigate()
  const { t } = useTranslation()
  const { showSuccess, showError } = useToast()
  const statusLabel = useStatusLabel()
  const updateStatusMutation = useUpdateIdentityProviderStatus()
  const deleteProviderMutation = useDeleteIdentityProvider()
  // The menu offers only what the caller's role can do; the server refuses the rest (UIX-298).
  const mayEdit = useCanAccess()(`/providers/identity/${provider.identity_provider_id}/edit`)
  const mayUpdate = useCan("idp:update")
  const mayDelete = useCan("idp:delete")

  const changeStatus = async (status: IdentityProviderStatus) => {
    try {
      await updateStatusMutation.mutateAsync({
        identityProviderId: provider.identity_provider_id,
        data: { status }
      })
      showSuccess(t("identityProviders.actions.statusUpdated", { status: statusLabel(status) }))
    } catch (error) {
      showError(error)
    }
  }

  // Availability mirrors backend rules: system identity providers can't change
  // status or be deleted; the default provider also can't be deactivated/deleted.
  const isActive = provider.status === "active"
  const canActivate = mayUpdate && !provider.is_system && !isActive
  const canDeactivate = mayUpdate && !provider.is_system && isActive && !provider.is_default
  const canDelete = mayDelete && !provider.is_system && !provider.is_default

  const items: RowActionItem[] = [
    {
      key: "view",
      label: t("identityProviders.actions.view"),
      icon: Eye,
      onSelect: () => navigate(`/providers/identity/${provider.identity_provider_id}`),
    },
    ...(mayEdit
      ? [
          {
            key: "edit",
            label: t("identityProviders.actions.edit"),
            icon: Edit,
            onSelect: () => navigate(`/providers/identity/${provider.identity_provider_id}/edit`),
          } satisfies RowActionItem,
        ]
      : []),
    ...(canActivate
      ? [
          {
            key: "activate",
            label: t("identityProviders.actions.activate"),
            icon: Play,
            onSelect: () => changeStatus("active"),
            confirm: {
              title: t("identityProviders.actions.activateTitle"),
              description: t("identityProviders.actions.activateDescription"),
              confirmText: t("identityProviders.actions.activateConfirm"),
            },
          } satisfies RowActionItem,
        ]
      : []),
    ...(canDeactivate
      ? [
          {
            key: "deactivate",
            label: t("identityProviders.actions.deactivate"),
            icon: Pause,
            destructive: true,
            onSelect: () => changeStatus("inactive"),
            confirm: {
              title: t("identityProviders.actions.deactivateTitle"),
              description: t("identityProviders.actions.deactivateDescription"),
              confirmText: t("identityProviders.actions.deactivateConfirm"),
            },
          } satisfies RowActionItem,
        ]
      : []),
    ...(canDelete
      ? [
          {
            key: "delete",
            label: t("identityProviders.actions.delete"),
            icon: Trash2,
            destructive: true,
            separatorBefore: true,
            onSelect: async () => {
              try {
                await deleteProviderMutation.mutateAsync(provider.identity_provider_id)
                showSuccess(t("identityProviders.actions.deleted"))
              } catch (error) {
                showError(error)
              }
            },
            confirm: {
              title: t("identityProviders.actions.deleteTitle"),
              description: t("identityProviders.actions.deleteDescription"),
              destructive: true,
              itemName: provider.name,
            },
          } satisfies RowActionItem,
        ]
      : []),
  ]

  return <RowActions items={items} />
}
