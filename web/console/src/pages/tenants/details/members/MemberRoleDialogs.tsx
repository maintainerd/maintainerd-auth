import { useEffect, useState } from "react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { FormSelectField } from "@/components/form"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { useInviteTenantMember, useUpdateTenantMemberRole } from "@/hooks/useTenantMembers"
import { useToast } from "@/hooks/useToast"
import type { TenantMember } from "@/services/api/tenants/members"
import { useTranslation } from "react-i18next"
import type { TFunction } from "i18next"

type MemberRole = "admin" | "member"

const roleOptions = (t: TFunction) => [
  { value: "member", label: t("tenants.members.roles.member") },
  { value: "admin", label: t("tenants.members.roles.admin") },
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

  const save = async () => {
    if (!member) return
    try {
      await mutation.mutateAsync({ tenant_member_id: member.tenant_member_id, role })
      showSuccess(t("tenants.members.changeRole.success"))
      onOpenChange(false)
    } catch (error) {
      showError(error)
    }
  }

  return (
    <Dialog open={!!member} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{t("tenants.members.changeRole.title")}</DialogTitle>
          <DialogDescription>{member?.user.fullname}</DialogDescription>
        </DialogHeader>
        <div className="space-y-2">
          <FormSelectField id="member-role" label={t("tenants.members.roleLabel")} options={roleOptions(t)} value={role} onValueChange={(v) => setRole(v as MemberRole)} required />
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

/** Invites an email address to join the tenant (MTN-006). */
export function InviteMemberDialog({
  tenantId,
  open,
  onOpenChange,
}: {
  tenantId: string
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const { showSuccess, showError } = useToast()
  const mutation = useInviteTenantMember(tenantId)
  const [email, setEmail] = useState("")
  const [role, setRole] = useState<MemberRole>("member")
  useEffect(() => {
    if (!open) {
      setEmail("")
      setRole("member")
    }
  }, [open])

  const send = async () => {
    try {
      await mutation.mutateAsync({ email: email.trim(), role })
      showSuccess(t("tenants.members.invite.success", { email: email.trim() }))
      onOpenChange(false)
    } catch (error) {
      showError(error)
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{t("tenants.members.invite.title")}</DialogTitle>
          <DialogDescription>{t("tenants.members.invite.description")}</DialogDescription>
        </DialogHeader>
        <div className="space-y-4">
          <div className="space-y-2">
            <Label htmlFor="invite-email">{t("tenants.members.invite.email")} <span className="text-destructive">*</span></Label>
            <Input id="invite-email" type="email" autoComplete="off" value={email} onChange={(e) => setEmail(e.target.value)} />
          </div>
          <div className="space-y-2">
            <FormSelectField id="invite-role" label={t("tenants.members.roleLabel")} options={roleOptions(t)} value={role} onValueChange={(v) => setRole(v as MemberRole)} required />
            <p className="text-xs text-muted-foreground">{t("tenants.members.roleHint")}</p>
          </div>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)} disabled={mutation.isPending}>{t("common.actions.cancel")}</Button>
          <Button onClick={send} disabled={mutation.isPending || !/^\S+@\S+\.\S+$/.test(email.trim())}>{t("tenants.members.invite.send")}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
