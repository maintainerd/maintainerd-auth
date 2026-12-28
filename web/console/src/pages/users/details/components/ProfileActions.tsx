import { MoreHorizontal, Edit, Trash2, CheckCircle } from "lucide-react"
import { useTranslation } from "react-i18next"
import {
  Button,
  DropdownMenu,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@maintainerd/maintainerd-ui"
import { DropdownMenuContent } from "@/components/dropdown-menu"
import { useCan } from "@/hooks/useAccess"
import type { UserProfile } from "@/services/api/users/types"

interface ProfileActionsProps {
  profile: UserProfile
  onEdit: (profile: UserProfile) => void
  onDelete: (profile: UserProfile) => void
  onSetAsDefault: (profile: UserProfile) => void
}

export function ProfileActions({ profile, onEdit, onDelete, onSetAsDefault }: ProfileActionsProps) {
  const { t } = useTranslation()
  const mayUpdate = useCan("user:update")
  const mayDelete = useCan("user:delete") && !profile.is_default
  if (!mayUpdate && !mayDelete) return null
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button data-md-icon-action-button variant="ghost" className="h-8 w-8 p-0">
          <span className="sr-only">{t("common.actions.openMenu")}</span>
          <MoreHorizontal className="h-4 w-4" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {mayUpdate && (
          <DropdownMenuItem onClick={() => onEdit(profile)}>
            <Edit className="mr-2 h-4 w-4" />
            {t("users.profileActions.edit")}
          </DropdownMenuItem>
        )}

        {mayUpdate && !profile.is_default && (
          <DropdownMenuItem onClick={() => onSetAsDefault(profile)}>
            <CheckCircle className="mr-2 h-4 w-4" />
            {t("users.profileActions.setDefault")}
          </DropdownMenuItem>
        )}

        {mayUpdate && mayDelete && <DropdownMenuSeparator />}

        {mayDelete && (
          <DropdownMenuItem
            onClick={() => onDelete(profile)}
            className="text-destructive focus:text-destructive"
          >
            <Trash2 className="mr-2 h-4 w-4" />
            {t("users.profileActions.delete")}
          </DropdownMenuItem>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
