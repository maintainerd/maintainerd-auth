import { Edit, Trash2, Play, Pause, type LucideIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { useCan } from "@/hooks/useAccess"
import { RowActions, type RowActionItem } from "@/components/data-table"
import {
  useDeleteIpRestrictionRule,
  useUpdateIpRestrictionRuleStatus,
} from "@/hooks/useIpRestrictionRules"
import { useToast } from "@/hooks/useToast"
import type { IpRestrictionRule } from "@/services/api/ip-restriction-rules/types"

interface IpRestrictionActionsProps {
  rule: IpRestrictionRule
  onEdit: (rule: IpRestrictionRule) => void
}

interface StatusAction {
  status: "active" | "inactive"
  key: "deactivate" | "activate"
  icon: LucideIcon
}

const STATUS_TRANSITIONS: Record<"active" | "inactive", StatusAction[]> = {
  active: [
    {
      status: "inactive",
      key: "deactivate",
      icon: Pause,
    },
  ],
  inactive: [
    {
      status: "active",
      key: "activate",
      icon: Play,
    },
  ],
}

export function IpRestrictionActions({ rule, onEdit }: IpRestrictionActionsProps) {
  const { t } = useTranslation()
  const canUpdate = useCan("ip-restriction-rule:update")
  const canDelete = useCan("ip-restriction-rule:delete")
  const { showSuccess, showError } = useToast()
  const updateStatusMutation = useUpdateIpRestrictionRuleStatus()
  const deleteRuleMutation = useDeleteIpRestrictionRule()

  const changeStatus = async (status: "active" | "inactive") => {
    try {
      await updateStatusMutation.mutateAsync({
        id: rule.ipRestrictionRuleId,
        data: { status },
      })
      showSuccess(status === "active" ? t("security.ipRestrictions.actions.toast.activated") : t("security.ipRestrictions.actions.toast.deactivated"))
    } catch (error) {
      showError(error)
    }
  }

  const editItems: RowActionItem[] = [
    {
      key: "edit",
      label: t("security.ipRestrictions.actions.edit"),
      icon: Edit,
      onSelect: () => onEdit(rule),
    },
    ...STATUS_TRANSITIONS[rule.status].map(
      (action): RowActionItem => ({
        key: `status-${action.status}`,
        label: t(`security.ipRestrictions.actions.${action.key}.label`),
        icon: action.icon,
        // Deactivate takes the rule out of enforcement → destructive (red
        // confirm). Activate is restorative → default.
        destructive: action.status !== "active",
        onSelect: () => changeStatus(action.status),
        confirm: {
          title: t(`security.ipRestrictions.actions.${action.key}.title`),
          description: t(`security.ipRestrictions.actions.${action.key}.description`),
          confirmText: t(`security.ipRestrictions.actions.${action.key}.label`),
        },
      }),
    ),
  ]

  const deleteItems: RowActionItem[] = [
    {
      key: "delete",
      label: t("security.ipRestrictions.actions.delete.label"),
      icon: Trash2,
      destructive: true,
      separatorBefore: true,
      onSelect: async () => {
        try {
          await deleteRuleMutation.mutateAsync(rule.ipRestrictionRuleId)
          showSuccess(t("security.ipRestrictions.actions.toast.deleted"))
        } catch (error) {
          showError(error)
        }
      },
      confirm: {
        title: t("security.ipRestrictions.actions.delete.title"),
        description: t("security.ipRestrictions.actions.delete.description"),
        destructive: true,
        itemName: rule.ipAddress,
      },
    },
  ]

  // Read-only roles are not offered the write actions (UIX-290); the server would answer 403.
  const items = [...(canUpdate ? editItems : []), ...(canDelete ? deleteItems : [])]
  if (items.length > 0 && items[0].separatorBefore) items[0] = { ...items[0], separatorBefore: false }

  return <RowActions items={items} />
}
