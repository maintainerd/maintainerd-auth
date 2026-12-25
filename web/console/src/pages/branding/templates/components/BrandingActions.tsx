import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Eye, Edit, Trash2, CheckCircle2, RotateCcw } from "lucide-react"
import { RowActions, type RowActionItem } from "@/components/data-table"
import { useActivateBranding, useDeleteBranding, useRestoreBranding } from "@/hooks/useBranding"
import { useCan, useCanAccess } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import type { Branding } from "@/services/api/branding/types"
import { brandingThemesBackState } from "../brandingNavigation"

interface BrandingActionsProps {
  branding: Branding
}

export function BrandingActions({ branding }: BrandingActionsProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError } = useToast()
  const activateMutation = useActivateBranding()
  const restoreMutation = useRestoreBranding()
  const deleteMutation = useDeleteBranding()
  // The menu offers only what the caller's role can do; the server refuses the rest
  // (UIX-298). Restore is an update of the theme on the server.
  const mayEdit = useCanAccess()(`/branding/templates/${branding.branding_id}/edit`)
  const mayActivate = useCan("branding:activate")
  const mayDelete = useCan("branding:delete")

  const items: RowActionItem[] = [
    {
      key: "view",
      label: t("branding.themes.actions.viewDetails"),
      icon: Eye,
      onSelect: () => navigate(`/branding/templates/${branding.branding_id}`, { state: brandingThemesBackState() }),
    },
    ...(mayEdit
      ? [
          {
            key: "edit",
            label: t("branding.themes.actions.edit"),
            icon: Edit,
            onSelect: () =>
              navigate(`/branding/templates/${branding.branding_id}/edit`, { state: brandingThemesBackState() }),
          } satisfies RowActionItem,
        ]
      : []),
    ...(mayEdit && branding.is_system
      ? [
          {
            key: "restore",
            label: t("branding.themes.actions.restore"),
            icon: RotateCcw,
            onSelect: async () => {
              try {
                await restoreMutation.mutateAsync(branding.branding_id)
                showSuccess(t("branding.themes.actions.restored", { name: branding.name }))
              } catch (error) {
                showError(error)
              }
            },
            confirm: {
              title: t("branding.themes.actions.restoreTitle"),
              description: t("branding.themes.actions.restoreDescription", { name: branding.name }),
              confirmText: t("branding.themes.actions.restore"),
            },
          } satisfies RowActionItem,
        ]
      : []),
    // System themes can be edited and activated but never deleted.
    ...(mayActivate && !branding.is_active
      ? [
          {
            key: "activate",
            label: t("branding.themes.actions.activate"),
            icon: CheckCircle2,
            onSelect: async () => {
              try {
                await activateMutation.mutateAsync(branding.branding_id)
                showSuccess(t("branding.themes.actions.activated", { name: branding.name }))
              } catch (error) {
                showError(error)
              }
            },
            confirm: {
              title: t("branding.themes.actions.activateTitle"),
              description: t("branding.themes.actions.activateDescriptionList", { name: branding.name }),
              confirmText: t("branding.themes.actions.activate"),
            },
          } satisfies RowActionItem,
        ]
      : []),
    ...(mayDelete && !branding.is_system
      ? [
          {
            key: "delete",
            label: t("branding.themes.actions.delete"),
            icon: Trash2,
            destructive: true,
            separatorBefore: true,
            onSelect: async () => {
              try {
                await deleteMutation.mutateAsync(branding.branding_id)
                showSuccess(t("branding.themes.actions.deleted"))
              } catch (error) {
                showError(error)
              }
            },
            confirm: {
              title: t("branding.themes.actions.delete"),
              description: t("branding.themes.actions.deleteDescriptionList"),
              destructive: true,
              itemName: branding.name,
            },
          } satisfies RowActionItem,
        ]
      : []),
  ]

  return <RowActions items={items} />
}
