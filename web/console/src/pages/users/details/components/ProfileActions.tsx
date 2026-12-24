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
import type { UserProfile } from "@/services/api/users/types"

interface ProfileActionsProps {
  profile: UserProfile
  onEdit: (profile: UserProfile) => void
  onDelete: (profile: UserProfile) => void
  onSetAsDefault: (profile: UserProfile) => void
}

export function ProfileActions({ profile, onEdit, onDelete, onSetAsDefault }: ProfileActionsProps) {
  const { t } = useTranslation()
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button data-md-icon-action-button variant="ghost" className="h-8 w-8 p-0">
          <span className="sr-only">{t("common.actions.openMenu")}</span>
          <MoreHorizontal className="h-4 w-4" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuItem onClick={() => onEdit(profile)}>
          <Edit className="mr-2 h-4 w-4" />
          {t("users.profileActions.edit")}
        </DropdownMenuItem>
        
        {!profile.is_default && (
          <DropdownMenuItem onClick={() => onSetAsDefault(profile)}>
            <CheckCircle className="mr-2 h-4 w-4" />
            {t("users.profileActions.setDefault")}
          </DropdownMenuItem>
        )}

        {!profile.is_default && <DropdownMenuSeparator />}
        
        {!profile.is_default && (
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
