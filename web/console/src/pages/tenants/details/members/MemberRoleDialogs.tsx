import { useEffect, useState } from "react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { FormSelectField } from "@/components/form"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { useInviteTenantMember, useUpdateTenantMemberRole } from "@/hooks/useTenantMembers"
import { useToast } from "@/hooks/useToast"
import type { TenantMember } from "@/services/api/tenants/members"

type MemberRole = "admin" | "member"

const ROLE_OPTIONS = [
  { value: "member", label: "Member" },
  { value: "admin", label: "Admin" },
]
const ROLE_HINT = "Admins can add and remove members. Ownership moves only through Transfer Ownership."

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
      showSuccess("Role updated")
      onOpenChange(false)
    } catch (error) {
      showError(error)
    }
  }

  return (
    <Dialog open={!!member} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Change role</DialogTitle>
          <DialogDescription>{member?.user.fullname}</DialogDescription>
        </DialogHeader>
        <div className="space-y-2">
          <FormSelectField id="member-role" label="Role" options={ROLE_OPTIONS} value={role} onValueChange={(v) => setRole(v as MemberRole)} required />
          <p className="text-xs text-muted-foreground">{ROLE_HINT}</p>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)} disabled={mutation.isPending}>Cancel</Button>
          <Button onClick={save} disabled={mutation.isPending || role === member?.role}>Save role</Button>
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
      showSuccess(`Invitation sent to ${email.trim()}`)
      onOpenChange(false)
    } catch (error) {
      showError(error)
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Invite member</DialogTitle>
          <DialogDescription>They join this tenant when they accept the emailed invitation.</DialogDescription>
        </DialogHeader>
        <div className="space-y-4">
          <div className="space-y-2">
            <Label htmlFor="invite-email">Email <span className="text-destructive">*</span></Label>
            <Input id="invite-email" type="email" autoComplete="off" value={email} onChange={(e) => setEmail(e.target.value)} />
          </div>
          <div className="space-y-2">
            <FormSelectField id="invite-role" label="Role" options={ROLE_OPTIONS} value={role} onValueChange={(v) => setRole(v as MemberRole)} required />
            <p className="text-xs text-muted-foreground">{ROLE_HINT}</p>
          </div>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)} disabled={mutation.isPending}>Cancel</Button>
          <Button onClick={send} disabled={mutation.isPending || !/^\S+@\S+\.\S+$/.test(email.trim())}>Send invitation</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
