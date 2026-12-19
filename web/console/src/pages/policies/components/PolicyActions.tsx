import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Eye, Edit, Play, Pause, Trash2 } from "lucide-react"
import { RowActions, type RowActionItem } from "@/components/data-table"
import type { Policy, PolicyStatus } from "@/services/api/policies/types"
import { useDeletePolicy, useUpdatePolicyStatus } from "@/hooks/usePolicies"
import { useToast } from "@/hooks/useToast"
import { useStatusLabel } from "@/components/badges"

interface PolicyActionsProps {
  policy: Policy
}

export function PolicyActions({ policy }: PolicyActionsProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError } = useToast()
  const statusLabel = useStatusLabel()
  const deletePolicyMutation = useDeletePolicy()
  const updateStatusMutation = useUpdatePolicyStatus()

  const changeStatus = async (status: PolicyStatus) => {
    try {
      await updateStatusMutation.mutateAsync({ policyId: policy.policy_id, data: { status } })
      showSuccess(t("policies.toasts.statusUpdated", { status: statusLabel(status) }))
    } catch (error) {
      showError(error)
    }
  }

  // Availability mirrors the backend rules: system policies cannot be edited,
  // change status, or be deleted.
  const isActive = policy.status === "active"
  const canMutate = !policy.is_system

  const items: RowActionItem[] = [
    {
      key: "view",
      label: t("policies.actions.viewDetails"),
      icon: Eye,
      onSelect: () => navigate(`/policies/${policy.policy_id}`),
    },
    ...(canMutate
      ? [
          {
            key: "edit",
            label: t("policies.actions.edit"),
            icon: Edit,
            onSelect: () => navigate(`/policies/${policy.policy_id}/edit`),
          } satisfies RowActionItem,
        ]
      : []),
    ...(canMutate
      ? isActive
        ? [
            {
              key: "deactivate",
              label: t("policies.actions.deactivate"),
              icon: Pause,
              destructive: true,
              onSelect: () => changeStatus("inactive"),
              confirm: {
                title: t("policies.deactivateDialog.title"),
                description: t("policies.deactivateDialog.description"),
                confirmText: t("policies.deactivateDialog.confirm"),
              },
            } satisfies RowActionItem,
          ]
        : [
            {
              key: "activate",
              label: t("policies.actions.activate"),
              icon: Play,
              onSelect: () => changeStatus("active"),
              confirm: {
                title: t("policies.activateDialog.title"),
                description: t("policies.activateDialog.description"),
                confirmText: t("policies.activateDialog.confirm"),
              },
            } satisfies RowActionItem,
          ]
      : []),
    ...(canMutate
      ? [
          {
            key: "delete",
            label: t("policies.actions.delete"),
            icon: Trash2,
            destructive: true,
            separatorBefore: true,
            onSelect: async () => {
              try {
                await deletePolicyMutation.mutateAsync(policy.policy_id)
                showSuccess(t("policies.toasts.deleted"))
              } catch (error) {
                showError(error)
              }
            },
            confirm: {
              title: t("policies.deleteDialog.title"),
              description: t("policies.deleteDialog.description"),
              destructive: true,
              itemName: policy.name,
            },
          } satisfies RowActionItem,
        ]
      : []),
  ]

  return <RowActions items={items} />
}
