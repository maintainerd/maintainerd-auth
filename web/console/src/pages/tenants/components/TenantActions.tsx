import { Eye, Edit, Trash2, Play, Pause, Ban, type LucideIcon } from "lucide-react"
import { useNavigate } from "react-router-dom"
import { RowActions, type RowActionItem } from "@/components/data-table"
import { useDeleteTenant, useUpdateTenantStatus } from "@/hooks/useTenants"
import { useControlledMode } from "@/hooks/useSetup"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import type { TenantEntity, TenantStatus } from "@/services/api/tenants/types"
import { useTranslation } from "react-i18next"
import { useStatusLabel } from "@/components/badges"

interface TenantActionsProps {
  tenant: TenantEntity
}

interface StatusAction {
  status: TenantStatus
  labelKey: "tenants.actions.activate" | "tenants.actions.deactivate" | "tenants.actions.suspend"
  descriptionKey:
    | "tenants.actions.activateDescription"
    | "tenants.actions.deactivateDescription"
    | "tenants.actions.suspendDescription"
    | "tenants.actions.reactivateSuspendedDescription"
    | "tenants.actions.activatePendingDescription"
    | "tenants.actions.suspendPendingDescription"
  icon: LucideIcon
}

// The backend applies no from-state transition guard — PUT /tenants/{id}/status
// accepts any of the four statuses regardless of the current one
// (maintainerd-auth internal/tenant/service_tenant.go:342-390; the target value
// is constrained to active/inactive/pending/suspended by
// internal/tenant/validation_tenant.go:102-109). So this map curates the
// transitions worth OFFERING per status; it does not encode a state machine.
//
// Partial<> is load-bearing, not cosmetic: a status with no entry must degrade
// to "no status actions" rather than yield undefined at the lookup below. A
// `pending` tenant — the state setup leaves the system tenant in until its
// first owner is assigned — hit exactly that hole and threw on .map(), blanking
// the entire tenants listing on render.
const STATUS_ACTIONS: Partial<Record<TenantStatus, StatusAction[]>> = {
  inactive: [
    {
      status: "active",
      labelKey: "tenants.actions.activate",
      descriptionKey: "tenants.actions.activateDescription",
      icon: Play,
    },
  ],
  active: [
    {
      status: "inactive",
      labelKey: "tenants.actions.deactivate",
      descriptionKey: "tenants.actions.deactivateDescription",
      icon: Pause,
    },
    {
      status: "suspended",
      labelKey: "tenants.actions.suspend",
      descriptionKey: "tenants.actions.suspendDescription",
      icon: Ban,
    },
  ],
  suspended: [
    {
      status: "active",
      labelKey: "tenants.actions.activate",
      descriptionKey: "tenants.actions.reactivateSuspendedDescription",
      icon: Play,
    },
  ],
  // A pending tenant is one still awaiting its first owner. Assigning an owner
  // flips it to active on the backend automatically
  // (internal/tenant/service_member.go:151-156); these are the manual overrides
  // for operators who do not want to wait for or grant ownership.
  pending: [
    {
      status: "active",
      labelKey: "tenants.actions.activate",
      descriptionKey: "tenants.actions.activatePendingDescription",
      icon: Play,
    },
    {
      status: "suspended",
      labelKey: "tenants.actions.suspend",
      descriptionKey: "tenants.actions.suspendPendingDescription",
      icon: Ban,
    },
  ],
}

export function TenantActions({ tenant }: TenantActionsProps) {
  const navigate = useNavigate()
  const { t } = useTranslation()
  const { showSuccess, showError } = useToast()
  const statusLabel = useStatusLabel()
  const updateStatusMutation = useUpdateTenantStatus()
  const deleteTenantMutation = useDeleteTenant()
  // Status and delete belong to the control plane on a controlled instance.
  const controlled = useControlledMode()
  // A role that may only read tenants is offered no write (UIX-269).
  const canUpdate = useCan("tenant:update")
  const canDelete = useCan("tenant:delete")

  const changeStatus = async (status: TenantStatus) => {
    try {
      await updateStatusMutation.mutateAsync({ tenantId: tenant.tenant_id, status })
      showSuccess(t("tenants.actions.statusUpdated", { status: statusLabel(status) }))
    } catch (error) {
      showError(error)
    }
  }

  const items: RowActionItem[] = [
    {
      key: "view",
      label: t("tenants.actions.view"),
      icon: Eye,
      onSelect: () => navigate(`/tenants/${tenant.tenant_id}`),
    },
    ...(canUpdate
      ? [
          {
            key: "edit",
            label: t("tenants.actions.edit"),
            icon: Edit,
            onSelect: () => navigate(`/tenants/${tenant.tenant_id}/edit`),
          } satisfies RowActionItem,
        ]
      : []),
    // `?? []` keeps an unmapped status (a value a newer backend emits that this
    // build has never heard of) to a degraded menu instead of a render crash.
    // The root tenant's status never changes and it cannot be deleted (MTN-011).
    ...(controlled || tenant.is_system || !canUpdate ? [] : STATUS_ACTIONS[tenant.status] ?? []).map(
      (action): RowActionItem => ({
        key: `status-${action.status}`,
        label: t(action.labelKey),
        icon: action.icon,
        // Deactivate/Suspend lock users out → destructive (red). Activate is
        // restorative → default.
        destructive: action.status !== "active",
        onSelect: () => changeStatus(action.status),
        confirm: {
          title: t(action.labelKey),
          description: t(action.descriptionKey),
          confirmText: t(action.labelKey),
        },
      }),
    ),
    {
      key: "delete",
      label: t("tenants.actions.delete"),
      icon: Trash2,
      destructive: true,
      separatorBefore: true,
      onSelect: async () => {
        try {
          await deleteTenantMutation.mutateAsync({ tenantId: tenant.tenant_id, confirmName: tenant.name })
          showSuccess(t("tenants.actions.deleted"))
        } catch (error) {
          showError(error)
        }
      },
      confirm: {
        title: t("tenants.actions.delete"),
        description: t("tenants.actions.deleteDescription"),
        destructive: true,
        // The backend checks this against the tenant's name (confirm_name).
        itemName: tenant.name,
      },
    },
  ]

  return <RowActions items={controlled || tenant.is_system || !canDelete ? items.filter((item) => item.key !== "delete") : items} />
}
