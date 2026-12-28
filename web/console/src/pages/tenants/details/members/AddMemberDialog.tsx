import { useState, useEffect } from "react"
import { Search, Plus, User } from "lucide-react"
import {
  Button,
  Input,
  Label,
  Checkbox,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  ListSkeleton,
} from "@maintainerd/maintainerd-ui"
import { FormSelectField } from "@/components/form"
import { useAddTenantMember, useTenantMembers } from "@/hooks/useTenantMembers"
import { useMembershipCandidates } from "@/hooks/useUsers"
import { useToast } from "@/hooks/useToast"
import { useSubmitOnce } from "@/hooks/useSubmitOnce"
import { useTenant } from '@/hooks/useTenant'
import { useTranslation } from "react-i18next"

interface AddMemberDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  tenantId?: string
  /** Only root IT may make someone the owner directly (TEN-003). */
  canAssignOwner?: boolean
  /** Only the owner or root IT may make someone an admin (MTN-024). */
  canMakeAdmin?: boolean
}

export function AddMemberDialog({ open, onOpenChange, tenantId: propTenantId, canAssignOwner = false, canMakeAdmin = false }: AddMemberDialogProps) {
  const { currentTenant } = useTenant()
  const tenantId = propTenantId || currentTenant?.tenant_id || ''
  const { t } = useTranslation()
  const { showSuccess, showError } = useToast()
  const [selectedUserId, setSelectedUserId] = useState<string>("")
  const [role, setRole] = useState<'owner' | 'admin' | 'member'>('member')
  const [userSearchQuery, setUserSearchQuery] = useState("")
  
  const addMemberMutation = useAddTenantMember(tenantId)

  const ownUsers = !currentTenant?.is_system
  const { data: candidatesData, isLoading: isLoadingUsers, isError } = useMembershipCandidates(
    { search: userSearchQuery || undefined, page: 1, limit: 100 },
    { enabled: open, ownUsers },
  )

  // Fetch existing members to filter them out
  const { data: membersData } = useTenantMembers(tenantId, {
    page: 1,
    limit: 1000 // Get all members to filter
  })

  // Reset form when dialog opens/closes
  useEffect(() => {
    if (!open) {
      setSelectedUserId("")
      setRole('member')
      setUserSearchQuery("")
    }
  }, [open])

  // A fast double click lands before the button re-renders disabled; a ref guard
  // keeps it to one request (UIX-267).
  const handleSubmit = useSubmitOnce(async () => {
    if (!selectedUserId) {
      showError(t("tenants.members.add.selectUserError"))
      return
    }

    try {
      await addMemberMutation.mutateAsync({
        user_id: selectedUserId,
        role
      })
      showSuccess(t("tenants.members.add.success"))
      onOpenChange(false)
    } catch (error) {
      showError(error)
    }
  })

  const isLoading = addMemberMutation.isPending

  const users = candidatesData?.rows ?? []
  // A member is the tenant's own copy of a pool user, so its user_id is not the
  // candidate's: match on what both rows share, the email and the username (UIX-268).
  const existing = membersData?.data?.rows ?? []
  const memberEmails = new Set(existing.map((m) => m.user.email?.toLowerCase()).filter(Boolean))
  const memberUsernames = new Set(existing.map((m) => m.user.username?.toLowerCase()).filter(Boolean))
  const hasOwner = membersData?.data?.rows?.some(m => m.role === 'owner') ?? false

  useEffect(() => {
    if (hasOwner && role === 'owner') {
      setRole('member')
    }
  }, [hasOwner, role])

  // Filter out users who are already members
  const availableUsers = users.filter(
    user =>
      !memberEmails.has(user.email?.toLowerCase()) &&
      !memberUsernames.has(user.username?.toLowerCase())
  )

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-2xl max-h-[90vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{t("tenants.members.add.title")}</DialogTitle>
          <DialogDescription>
            {t(ownUsers ? "tenants.members.add.descriptionOwn" : "tenants.members.add.description")}
          </DialogDescription>
        </DialogHeader>


        <div className="space-y-6 py-4">
          <div className="space-y-2">
            <FormSelectField
              id="role"
              label={t("tenants.members.add.roleLabel")}
              options={[
                { value: "member", label: t("tenants.members.roles.member") },
                ...(canMakeAdmin ? [{ value: "admin", label: t("tenants.members.roles.admin") }] : []),
                ...(canAssignOwner && !hasOwner ? [{ value: "owner", label: t("tenants.members.roles.owner") }] : []),
              ]}
              value={role}
              onValueChange={(value) => setRole(value as 'owner' | 'admin' | 'member')}
              required
            />
            <p className="text-xs text-muted-foreground">
              {t(role === "owner" ? "tenants.members.add.roleHintOwner" : "tenants.members.roleHint")}
            </p>
          </div>

          {/* User Selection */}
          <div className="space-y-3">
            <Label>
              {t("tenants.members.add.selectUser")} <span className="text-destructive">*</span>
            </Label>

            {/* Search Users */}
            <div className="relative">
              <Search className="absolute left-2 top-2.5 h-4 w-4 text-muted-foreground" />
              <Input
                placeholder={t("tenants.members.add.searchPlaceholder")}
                aria-label={t("tenants.members.add.searchPlaceholder")}
                value={userSearchQuery}
                onChange={(e) => setUserSearchQuery(e.target.value)}
                className="pl-8"
              />
            </div>

            {/* Users List */}
            <div data-md-checkbox-sub-container className="border rounded-lg max-h-[300px] overflow-y-auto">
              {isLoadingUsers && (
                <ListSkeleton rows={3} label={t("tenants.members.add.loadingUsers")} className="p-3" />
              )}

              {!isLoadingUsers && availableUsers.length === 0 && (
                <div className="text-center py-8 text-muted-foreground text-sm">
                  {t(isError ? "tenants.members.add.loadError" : userSearchQuery && users.length === 0 ? "tenants.members.add.noResults" : "tenants.members.add.allAdded")}
                </div>
              )}

              {!isLoadingUsers && availableUsers.length > 0 && (
                <div className="divide-y">
                  {availableUsers.map((user) => (
                    // The checkbox is the control; the row only widens its click target.
                    <div
                      key={user.user_id}
                      role="presentation"
                      className={`flex items-start gap-3 p-3 hover:bg-accent/50 transition-colors cursor-pointer ${
                        selectedUserId === user.user_id ? 'bg-accent' : ''
                      }`}
                      onClick={() => setSelectedUserId(user.user_id)}
                    >
                      <Checkbox
                        id={user.user_id}
                        checked={selectedUserId === user.user_id}
                        onCheckedChange={(checked) => {
                          setSelectedUserId(checked ? user.user_id : "")
                        }}
                        disabled={isLoading}
                      />
                      <label
                        htmlFor={user.user_id}
                        className="flex-1 cursor-pointer"
                      >
                        <div className="flex items-center gap-2 mb-1">
                          <User className="h-4 w-4 text-muted-foreground" />
                          <span className="font-medium">{user.fullname || user.username}</span>
                        </div>
                        <div className="text-sm text-muted-foreground">{user.email}</div>
                        {user.username && user.username !== user.email && (
                          <div className="text-xs text-muted-foreground mt-0.5">
                            @{user.username}
                          </div>
                        )}
                      </label>
                    </div>
                  ))}
                </div>
              )}
            </div>

            {selectedUserId && (
              <p className="text-sm text-muted-foreground">
                {t("tenants.members.add.oneSelected")}
              </p>
            )}
          </div>
        </div>

        <DialogFooter>
          <Button
            type="button"
            variant="outline"
            onClick={() => onOpenChange(false)}
            disabled={isLoading}
          >
            {t("common.actions.cancel")}
          </Button>
          <Button
            type="button"
            onClick={handleSubmit}
            disabled={!selectedUserId || isLoading}
            className="gap-2"
          >
            {isLoading ? (
              <>{t("common.actions.adding")}</>
            ) : (
              <>
                <Plus className="h-4 w-4" />
                {t("tenants.members.add.submit")}
              </>
            )}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
