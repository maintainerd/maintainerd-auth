import { useNavigate } from "react-router-dom"
import { Eye, Edit, Trash2, Play, Pause } from "lucide-react"
import { RowActions, type RowActionItem } from "@/components/data-table"
import {
  useUpdateWorkloadIdentity,
  useDeleteWorkloadIdentity,
} from "@/hooks/useWorkloadIdentity"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import type { WorkloadIdentityFederation } from "@/services/api/workload-identity/types"
import { useTranslation } from "react-i18next"

interface WorkloadIdentityActionsProps {
  federation: WorkloadIdentityFederation
  /** On the details page, where "View Details" would point at the page itself. */
  omitView?: boolean
}

export function WorkloadIdentityActions({ federation, omitView = false }: WorkloadIdentityActionsProps) {
  const navigate = useNavigate()
  const { t } = useTranslation()
  const { showSuccess, showError } = useToast()
  const updateMutation = useUpdateWorkloadIdentity()
  const deleteMutation = useDeleteWorkloadIdentity()

  // The menu offers only what the caller's role can do; the server refuses the rest (UIX-281).
  const mayUpdate = useCan("workload-identity-federation:update")
  const mayDelete = useCan("workload-identity-federation:delete")

  const federationId = federation.workload_identity_federation_id

  /**
   * Activation is a full-replace PUT, so every field has to be resent — omitting one
   * would clear it server-side.
   */
  const setActive = async (isActive: boolean) => {
    try {
      await updateMutation.mutateAsync({
        federationId,
        data: {
          name: federation.name,
          description: federation.description,
          issuer_url: federation.issuer_url,
          audience: federation.audience,
          subject_claim: federation.subject_claim,
          subject_pattern: federation.subject_pattern,
          allowed_scopes: federation.allowed_scopes,
          attribute_mapping: federation.attribute_mapping,
          is_active: isActive,
        },
      })
      showSuccess(isActive ? t("workloadIdentity.actions.activated") : t("workloadIdentity.actions.deactivated"))
    } catch (error) {
      showError(error)
    }
  }

  const items: RowActionItem[] = [
    ...(omitView
      ? []
      : [
          {
            key: "view",
            label: t("workloadIdentity.actions.view"),
            icon: Eye,
            onSelect: () => navigate(`/workload-identity/${federationId}`),
          } satisfies RowActionItem,
        ]),
    ...(mayUpdate
      ? [
          {
            key: "edit",
            label: t("workloadIdentity.actions.edit"),
            icon: Edit,
            onSelect: () => navigate(`/workload-identity/${federationId}/edit`),
          } satisfies RowActionItem,
        ]
      : []),
    ...(!mayUpdate
      ? []
      : federation.is_active
      ? [
          {
            key: "deactivate",
            label: t("workloadIdentity.actions.deactivate"),
            icon: Pause,
            // Red, like every other deactivate in the app: it locks a live workload
            // out. Activate is not destructive.
            destructive: true,
            onSelect: () => setActive(false),
            confirm: {
              title: t("workloadIdentity.actions.deactivate"),
              // Deactivation is the kill switch for a keyless credential, so say
              // plainly what stops working.
              description: t("workloadIdentity.actions.deactivateDescription"),
              confirmText: t("workloadIdentity.actions.deactivateConfirm"),
            },
          } satisfies RowActionItem,
        ]
      : [
          {
            key: "activate",
            label: t("workloadIdentity.actions.activate"),
            icon: Play,
            onSelect: () => setActive(true),
            confirm: {
              title: t("workloadIdentity.actions.activate"),
              description: t("workloadIdentity.actions.activateDescription"),
              confirmText: t("workloadIdentity.actions.activateConfirm"),
            },
          } satisfies RowActionItem,
        ]),
    ...(mayDelete
      ? [
        {
          key: "delete",
          label: t("workloadIdentity.actions.delete"),
          icon: Trash2,
          destructive: true,
          separatorBefore: true,
          onSelect: async () => {
            try {
              await deleteMutation.mutateAsync(federationId)
              showSuccess(t("workloadIdentity.actions.deleted"))
            } catch (error) {
              showError(error)
            }
          },
          confirm: {
            title: t("workloadIdentity.actions.delete"),
            description: t("workloadIdentity.actions.deleteDescription"),
            // Type-to-confirm: this instantly breaks machine authentication for a live
            // workload, with no credential to fall back on.
            destructive: true,
            itemName: federation.name,
          },
        } satisfies RowActionItem,
        ]
      : []),
  ]

  return <RowActions items={items} />
}
