import { useState } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Edit, Trash2, MoreVertical, Palette, CalendarDays, CheckCircle2, RotateCcw } from "lucide-react"
import {
  Button,
  DropdownMenu,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@maintainerd/maintainerd-ui"
import { DropdownMenuContent } from "@/components/dropdown-menu"
import { DeleteConfirmationDialog, ConfirmationDialog } from "@/components/dialog"
import { DetailHeaderCard, StatusBadge, type DetailAttribute } from "@/components/details"
import { useDeleteBranding, useActivateBranding, useRestoreBranding } from "@/hooks/useBranding"
import { useCan, useCanAccess } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import { formatDateTime } from "@/lib/format"
import { isHex } from "../../themeTokens"
import type { Branding } from "@/services/api/branding/types"

interface BrandingHeaderProps {
  branding: Branding
  brandingId: string
}

function primaryColor(b: Branding): string {
  const colors = b.metadata?.colors as Record<string, unknown> | undefined
  const value = colors?.primary
  if (typeof value === "string" && isHex(value)) return value
  return "#e2e8f0"
}

export function BrandingHeader({ branding, brandingId }: BrandingHeaderProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError } = useToast()
  const deleteMutation = useDeleteBranding()
  const activateMutation = useActivateBranding()
  const restoreMutation = useRestoreBranding()
  const [showDeleteDialog, setShowDeleteDialog] = useState(false)
  const [showActivateDialog, setShowActivateDialog] = useState(false)
  const [showRestoreDialog, setShowRestoreDialog] = useState(false)

  const listUrl = `/branding?tab=themes`
  const detailBase = `/branding/templates`

  // The header offers only what the caller's role can do; the server refuses the rest
  // (UIX-298). Restore is an update of the theme on the server.
  const mayEdit = useCanAccess()(`${detailBase}/${brandingId}/edit`)
  const canActivate = useCan("branding:activate") && !branding.is_active
  const canRestore = mayEdit && branding.is_system
  const canDelete = useCan("branding:delete") && !branding.is_system
  const hasMenu = canActivate || canRestore || canDelete

  const handleDelete = async () => {
    try {
      await deleteMutation.mutateAsync(brandingId)
      showSuccess(t("branding.themes.actions.deleted"))
      navigate(listUrl)
    } catch (error) {
      showError(error)
    }
  }

  const handleActivate = async () => {
    try {
      await activateMutation.mutateAsync(brandingId)
      showSuccess(t("branding.themes.actions.activated", { name: branding.name }))
    } catch (error) {
      showError(error)
    }
  }

  const handleRestore = async () => {
    try {
      await restoreMutation.mutateAsync(brandingId)
      showSuccess(t("branding.themes.actions.restored", { name: branding.name }))
    } catch (error) {
      showError(error)
    }
  }

  const attributes: DetailAttribute[] = [
    {
      icon: Palette,
      label: t("branding.themes.header.type"),
      value: branding.is_system ? t("branding.themes.header.systemTemplate") : t("branding.themes.header.customTemplate"),
    },
    {
      icon: CalendarDays,
      label: t("branding.themes.header.created"),
      value: formatDateTime(branding.created_at, "date"),
    },
    {
      icon: CalendarDays,
      label: t("branding.themes.header.lastUpdated"),
      value: formatDateTime(branding.updated_at, "date"),
    },
  ]

  return (
    <>
      <DetailHeaderCard
        leading={
          <div
            className="flex size-14 shrink-0 items-center justify-center rounded-xl border"
            style={{ backgroundColor: primaryColor(branding) }}
            aria-hidden
          />
        }
        title={branding.name}
        badge={<StatusBadge status={branding.is_active ? "active" : "inactive"} />}
        subtitle={branding.company_name || undefined}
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
                  navigate(`${detailBase}/${brandingId}/edit`, {
                    state: { from: `${detailBase}/${brandingId}`, backLabel: t("branding.themes.backToDetails") },
                  })
                }
              >
                <Edit className="size-4" />
                {t("branding.themes.header.edit")}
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
                    <DropdownMenuItem onClick={() => setShowActivateDialog(true)}>
                      <CheckCircle2 className="mr-2 size-4" />
                      {t("branding.themes.actions.activate")}
                    </DropdownMenuItem>
                  )}
                  {canRestore && (
                    <DropdownMenuItem onClick={() => setShowRestoreDialog(true)}>
                      <RotateCcw className="mr-2 size-4" />
                      {t("branding.themes.header.restore")}
                    </DropdownMenuItem>
                  )}
                  {canDelete && (
                    <DropdownMenuItem
                      onClick={() => setShowDeleteDialog(true)}
                      className="text-destructive focus:text-destructive"
                    >
                      <Trash2 className="mr-2 size-4" />
                      {t("branding.themes.actions.delete")}
                    </DropdownMenuItem>
                  )}
                </DropdownMenuContent>
              </DropdownMenu>
            )}
          </>
        }
      />

      <ConfirmationDialog
        open={showActivateDialog}
        onOpenChange={setShowActivateDialog}
        onConfirm={handleActivate}
        title={t("branding.themes.actions.activateTitle")}
        description={t("branding.themes.actions.activateDescription", { name: branding.name })}
        confirmText={t("branding.themes.actions.activate")}
        isLoading={activateMutation.isPending}
      />

      <ConfirmationDialog
        open={showRestoreDialog}
        onOpenChange={setShowRestoreDialog}
        onConfirm={handleRestore}
        title={t("branding.themes.actions.restoreTitle")}
        description={t("branding.themes.actions.restoreDescription", { name: branding.name })}
        confirmText={t("branding.themes.actions.restore")}
        isLoading={restoreMutation.isPending}
      />

      <DeleteConfirmationDialog
        open={showDeleteDialog}
        onOpenChange={setShowDeleteDialog}
        onConfirm={handleDelete}
        title={t("branding.themes.actions.delete")}
        description={t("branding.themes.actions.deleteDescription")}
        itemName={branding.name}
        isDeleting={deleteMutation.isPending}
      />
    </>
  )
}
