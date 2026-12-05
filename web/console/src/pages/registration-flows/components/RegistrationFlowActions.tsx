import { useNavigate } from "react-router-dom"
import { Eye, Edit, Trash2, Play, Pause } from "lucide-react"
import { RowActions, type RowActionItem } from "@/components/data-table"
import { useDeleteRegistrationFlow, useUpdateRegistrationFlowStatus } from "@/hooks/useRegistrationFlows"
import { useToast } from "@/hooks/useToast"
import type { RegistrationFlow, RegistrationFlowStatus } from "@/services/api/registration-flows/types"
import { useTranslation } from "react-i18next"

interface RegistrationFlowActionsProps {
  registrationFlow: RegistrationFlow
}

export function RegistrationFlowActions({ registrationFlow }: RegistrationFlowActionsProps) {
  const navigate = useNavigate()
  const { t } = useTranslation()
  const { showSuccess, showError } = useToast()
  const updateStatusMutation = useUpdateRegistrationFlowStatus()
  const deleteMutation = useDeleteRegistrationFlow()

  const changeStatus = async (status: RegistrationFlowStatus) => {
    try {
      await updateStatusMutation.mutateAsync({ registrationFlowId: registrationFlow.registration_flow_id, data: { status } })
      showSuccess(status === "active" ? t("registrationFlows.actions.activated") : t("registrationFlows.actions.deactivated"))
    } catch (error) {
      showError(error)
    }
  }

  // Availability mirrors the backend rules: system flows can't change status or be deleted.
  const isActive = registrationFlow.status === "active"
  const canActivate = !registrationFlow.is_system && !isActive
  const canDeactivate = !registrationFlow.is_system && isActive
  const canDelete = !registrationFlow.is_system

  const items: RowActionItem[] = [
    {
      key: "view",
      label: t("registrationFlows.actions.view"),
      icon: Eye,
      onSelect: () => navigate(`/registration-flows/${registrationFlow.registration_flow_id}`),
    },
    {
      key: "edit",
      label: t("registrationFlows.actions.edit"),
      icon: Edit,
      onSelect: () => navigate(`/registration-flows/${registrationFlow.registration_flow_id}/edit`),
    },
    ...(canActivate
      ? [
          {
            key: "activate",
            label: t("registrationFlows.actions.activate"),
            icon: Play,
            onSelect: () => changeStatus("active"),
            confirm: {
              title: t("registrationFlows.actions.activate"),
              description: t("registrationFlows.actions.activateDescription"),
              confirmText: t("registrationFlows.actions.activateConfirm"),
            },
          } satisfies RowActionItem,
        ]
      : []),
    ...(canDeactivate
      ? [
          {
            key: "deactivate",
            label: t("registrationFlows.actions.deactivate"),
            icon: Pause,
            destructive: true,
            onSelect: () => changeStatus("inactive"),
            confirm: {
              title: t("registrationFlows.actions.deactivate"),
              description: t("registrationFlows.actions.deactivateDescription"),
              confirmText: t("registrationFlows.actions.deactivateConfirm"),
            },
          } satisfies RowActionItem,
        ]
      : []),
    ...(canDelete
      ? [
          {
            key: "delete",
            label: t("registrationFlows.actions.delete"),
            icon: Trash2,
            destructive: true,
            separatorBefore: true,
            onSelect: async () => {
              try {
                await deleteMutation.mutateAsync(registrationFlow.registration_flow_id)
                showSuccess(t("registrationFlows.actions.deleted"))
              } catch (error) {
                showError(error)
              }
            },
            confirm: {
              title: t("registrationFlows.actions.delete"),
              description: t("registrationFlows.actions.deleteDescription"),
              destructive: true,
              itemName: registrationFlow.name,
            },
          } satisfies RowActionItem,
        ]
      : []),
  ]

  return <RowActions items={items} />
}
