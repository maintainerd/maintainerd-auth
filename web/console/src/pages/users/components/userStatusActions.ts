import { Play, Pause, Ban, type LucideIcon } from "lucide-react"
import type { UserStatus } from "@/services/api/users/types"

type StatusActionLabelKey = "users.actions.activate" | "users.actions.deactivate" | "users.actions.suspend"

interface StatusAction {
  status: UserStatus
  labelKey: StatusActionLabelKey
  descriptionKey:
    | "users.statusDialogs.activateInactive"
    | "users.statusDialogs.deactivate"
    | "users.statusDialogs.suspend"
    | "users.statusDialogs.activateSuspended"
    | "users.statusDialogs.activatePending"
  icon: LucideIcon
}

// Available status transitions per current status (exhaustive over UserStatus).
// The confirm dialog's title and button repeat the action's label.
export const STATUS_ACTIONS: Record<UserStatus, StatusAction[]> = {
  inactive: [
    { status: "active", labelKey: "users.actions.activate", descriptionKey: "users.statusDialogs.activateInactive", icon: Play },
  ],
  active: [
    { status: "inactive", labelKey: "users.actions.deactivate", descriptionKey: "users.statusDialogs.deactivate", icon: Pause },
    { status: "suspended", labelKey: "users.actions.suspend", descriptionKey: "users.statusDialogs.suspend", icon: Ban },
  ],
  suspended: [
    { status: "active", labelKey: "users.actions.activate", descriptionKey: "users.statusDialogs.activateSuspended", icon: Play },
  ],
  pending: [
    { status: "active", labelKey: "users.actions.activate", descriptionKey: "users.statusDialogs.activatePending", icon: Play },
  ],
}
