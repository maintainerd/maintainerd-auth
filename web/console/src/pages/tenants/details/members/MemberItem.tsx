import {
  Badge,
  Button,
  cn,
  DropdownMenu,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  InitialsAvatar,
} from "@maintainerd/maintainerd-ui"
import { DropdownMenuContent } from "@/components/dropdown-menu"
import { Shield, Trash2, MoreHorizontal, ArrowRightLeft } from "lucide-react"
import { ListingItemCard, ListingItemMeta } from "@/components/details"
import { useTranslation } from "react-i18next"
import { formatDateTime } from "@/lib/format"
import type { TenantMember } from "@/services/api/tenants/members"
import { memberName } from "./memberName"
import { StatusBadge } from "@/components/badges"

interface MemberItemProps {
  member: TenantMember
  onUpdateRole?: () => void
  onDelete?: (memberId: string, memberName: string) => void
  onTransferOwnership?: () => void
}

export function MemberItem({ member, onUpdateRole, onDelete, onTransferOwnership }: MemberItemProps) {
  const { t } = useTranslation()
  return (
    <ListingItemCard
      leading={<InitialsAvatar name={memberName(member)} className="size-9" />}
      action={
        (onUpdateRole || onDelete || onTransferOwnership) && (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button data-md-icon-action-button variant="ghost" size="icon-sm" className="p-0">
                <span className="sr-only">{t("common.actions.openMenu")}</span>
                <MoreHorizontal className="h-4 w-4" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              {onTransferOwnership && (
                <DropdownMenuItem onClick={onTransferOwnership}>
                  <ArrowRightLeft className="mr-2 h-4 w-4" />
                  {t("tenants.members.item.transferOwnership")}
                </DropdownMenuItem>
              )}
              {onTransferOwnership && (onUpdateRole || onDelete) && <DropdownMenuSeparator />}
              {onUpdateRole && (
                <DropdownMenuItem onClick={onUpdateRole}>
                  <Shield className="mr-2 h-4 w-4" />
                  {t("tenants.members.item.updateRole")}
                </DropdownMenuItem>
              )}
              {onUpdateRole && onDelete && <DropdownMenuSeparator />}
              {onDelete && (
                <DropdownMenuItem
                  onClick={() => onDelete(member.tenant_member_id, memberName(member))}
                  className="text-destructive"
                >
                  <Trash2 className="mr-2 h-4 w-4" />
                  {t("tenants.members.item.remove")}
                </DropdownMenuItem>
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        )
      }
    >
      <div className="min-w-0 space-y-1">
        <div className="flex flex-wrap items-center gap-2">
          <p className="text-sm font-medium">{memberName(member)}</p>
          <Badge
            variant="secondary"
            className={cn("text-xs capitalize", member.role === "owner" && "border-transparent bg-[var(--md-icon-container-bg,var(--tint))] text-[var(--md-icon-container-text,var(--tint-foreground))]")}
          >
            {member.role}
          </Badge>
          {member.user.status === 'active' && (
            <StatusBadge status="active" label={t("tenants.members.item.active")} />
          )}
        </div>
        <p className="text-sm text-muted-foreground">{member.user.email}</p>
        <ListingItemMeta>
          {member.user.username && (
            <span>@{member.user.username}</span>
          )}
          {member.user.phone && (
            <span>{member.user.phone}</span>
          )}
          <span>{t("tenants.members.item.added", { date: formatDateTime(member.created_at, "date") })}</span>
        </ListingItemMeta>
      </div>
    </ListingItemCard>
  )
}
