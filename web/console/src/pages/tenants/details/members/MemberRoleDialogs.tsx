import { useEffect, useState } from "react"
import {
  Button,
  Input,
  Label,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@maintainerd/maintainerd-ui"
import { FormSelectField } from "@/components/form"
import { useInviteTenantMember, useUpdateTenantMemberRole } from "@/hooks/useTenantMembers"
import { useToast } from "@/hooks/useToast"
import { useSubmitOnce } from "@/hooks/useSubmitOnce"
import type { TenantMember } from "@/services/api/tenants/members"
import { memberName } from "./memberName"
import { useTranslation } from "react-i18next"
import type { TFunction } from "i18next"

type MemberRole = "admin" | "member"

const roleOptions = (t: TFunction, canMakeAdmin: boolean) => [
  { value: "member", label: t("tenants.members.roles.member") },
  ...(canMakeAdmin ? [{ value: "admin", label: t("tenants.members.roles.admin") }] : []),
]

/** The owner (or root IT) switches a member between admin and member (TEN-003). */
export function UpdateMemberRoleDialog({
  tenantId,
  member,
  onOpenChange,
}: {
  tenantId: string
  member: TenantMember | null
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const { showSuccess, showError } = useToast()
  const mutation = useUpdateTenantMemberRole(tenantId)
  const [role, setRole] = useState<MemberRole>("member")
  useEffect(() => {
    if (member) setRole(member.role === "admin" ? "admin" : "member")
  }, [member])

  const save = useSubmitOnce(async () => {
    if (!member) return
    try {
      await mutation.mutateAsync({ tenant_member_id: member.tenant_member_id, role })
      showSuccess(t("tenants.members.changeRole.success"))
      onOpenChange(false)
    } catch (error) {
      showError(error)
    }
  })

  return (
    <Dialog open={!!member} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{t("tenants.members.changeRole.title")}</DialogTitle>
          <DialogDescription>{member && memberName(member)}</DialogDescription>
        </DialogHeader>
        <div className="space-y-2">
          <FormSelectField id="member-role" label={t("tenants.members.roleLabel")} options={roleOptions(t, true)} value={role} onValueChange={(v) => setRole(v as MemberRole)} required />
          <p className="text-xs text-muted-foreground">{t("tenants.members.roleHint")}</p>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)} disabled={mutation.isPending}>{t("common.actions.cancel")}</Button>
          <Button onClick={save} disabled={mutation.isPending || role === member?.role}>{t("tenants.members.changeRole.save")}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

/**
 * Invites an email address to join the tenant (MTN-006). Root IT invites the first
 * owner of a tenant without one this way, which is what makes it active (TEN-031).
 */
export function InviteMemberDialog({
  tenantId,
  open,
  onOpenChange,
  canInviteOwner = false,
  canMakeAdmin = false,
}: {
  tenantId: string
  open: boolean
  onOpenChange: (open: boolean) => void
  canInviteOwner?: boolean
  /** Only the owner or root IT may make someone an admin (MTN-024). */
  canMakeAdmin?: boolean
}) {
  const { t } = useTranslation()
  const { showSuccess, showError } = useToast()
  const mutation = useInviteTenantMember(tenantId)
  const [email, setEmail] = useState("")
  const [role, setRole] = useState<MemberRole | "owner">("member")
  useEffect(() => {
    if (!open) setEmail("")
    setRole(canInviteOwner ? "owner" : "member")
  }, [open, canInviteOwner])

  const send = useSubmitOnce(async () => {
    try {
      await mutation.mutateAsync({ email: email.trim(), role })
      showSuccess(t("tenants.members.invite.success", { email: email.trim() }))
      onOpenChange(false)
    } catch (error) {
      showError(error)
    }
  })

  const canSend = !mutation.isPending && /^\S+@\S+\.\S+$/.test(email.trim())

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{t("tenants.members.invite.title")}</DialogTitle>
          <DialogDescription>{t("tenants.members.invite.description")}</DialogDescription>
        </DialogHeader>
        <form
          id="invite-member-form"
          className="space-y-4"
          noValidate
          onSubmit={(e) => {
            e.preventDefault()
            if (canSend) void send()
          }}
        >
          <div className="space-y-2">
            <Label htmlFor="invite-email">{t("tenants.members.invite.email")} <span className="text-destructive">*</span></Label>
            <Input id="invite-email" type="email" autoComplete="off" value={email} onChange={(e) => setEmail(e.target.value)} />
          </div>
          <div className="space-y-2">
            <FormSelectField id="invite-role" label={t("tenants.members.roleLabel")} options={canInviteOwner ? [{ value: "owner", label: t("tenants.members.roles.owner") }, ...roleOptions(t, canMakeAdmin)] : roleOptions(t, canMakeAdmin)} value={role} onValueChange={(v) => setRole(v as typeof role)} required />
            <p className="text-xs text-muted-foreground">{t(canInviteOwner ? "tenants.members.invite.ownerHint" : "tenants.members.roleHint")}</p>
          </div>
        </form>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)} disabled={mutation.isPending}>{t("common.actions.cancel")}</Button>
          <Button type="submit" form="invite-member-form" disabled={!canSend}>{t("tenants.members.invite.send")}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
