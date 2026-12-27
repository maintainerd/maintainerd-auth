import { useState, useEffect, useMemo } from "react"
import { Search, ArrowRightLeft, User, AlertTriangle } from "lucide-react"
import {
  Button,
  Input,
  Label,
  Checkbox,
  Badge,
  Alert,
  AlertDescription,
  AlertTitle,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@maintainerd/maintainerd-ui"
import { useTransferTenantOwnership, useTenantMembers } from "@/hooks/useTenantMembers"
import { useToast } from "@/hooks/useToast"
import { useSubmitOnce } from "@/hooks/useSubmitOnce"
import type { TenantMember } from "@/services/api/tenants/members"
import { memberName } from "./memberName"
import { Trans, useTranslation } from "react-i18next"

interface TransferOwnershipDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  tenantId: string
  currentOwner: TenantMember
  /** Root IT reassigning another owner's tenant must say why (MTN-007). */
  requireReason?: boolean
}

export function TransferOwnershipDialog({ open, onOpenChange, tenantId, currentOwner, requireReason = false }: TransferOwnershipDialogProps) {
  const { t } = useTranslation()
  const { showSuccess, showError } = useToast()
  const [selectedMemberId, setSelectedMemberId] = useState<string>("")
  const [searchQuery, setSearchQuery] = useState("")
  const [reason, setReason] = useState("")

  const transferMutation = useTransferTenantOwnership(tenantId)

  const { data: membersData } = useTenantMembers(tenantId, {
    page: 1,
    limit: 1000,
  })

  useEffect(() => {
    if (!open) {
      setSelectedMemberId("")
      setSearchQuery("")
      setReason("")
    }
  }, [open])

  const handleSubmit = useSubmitOnce(async () => {
    if (!selectedMemberId) {
      showError(t("tenants.members.transfer.selectMemberError"))
      return
    }

    try {
      await transferMutation.mutateAsync({ memberId: selectedMemberId, reason: requireReason ? reason.trim() : undefined })
      showSuccess(t("tenants.members.transfer.success"))
      onOpenChange(false)
    } catch (error) {
      showError(error)
    }
  })

  const isLoading = transferMutation.isPending

  const eligibleMembers = useMemo(() => {
    const rows = membersData?.data?.rows ?? []
    // The backend transfers only to an active member (MTN-009).
    return rows.filter((m: TenantMember) => m.role !== 'owner' && m.user.status === 'active')
  }, [membersData?.data?.rows])

  const filteredMembers = useMemo(() => {
    if (!searchQuery) return eligibleMembers
    return eligibleMembers.filter((member: TenantMember) =>
      member.user.fullname.toLowerCase().includes(searchQuery.toLowerCase()) ||
      member.user.email.toLowerCase().includes(searchQuery.toLowerCase()) ||
      member.user.username.toLowerCase().includes(searchQuery.toLowerCase())
    )
  }, [eligibleMembers, searchQuery])

  const selectedMember = eligibleMembers.find((m: TenantMember) => m.tenant_member_id === selectedMemberId)

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-2xl max-h-[90vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{t("tenants.members.item.transferOwnership")}</DialogTitle>
          <DialogDescription>
            {t("tenants.members.transfer.description")}
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-6 py-4">
          <Alert variant="destructive">
            <AlertTriangle className="h-4 w-4" />
            <AlertTitle>{t("tenants.members.transfer.warningTitle")}</AlertTitle>
            <AlertDescription>
              {/* One child: the description is a grid, which would put the name on a line of its own. */}
              <p>
                <Trans
                  i18nKey="tenants.members.transfer.warningDescription"
                  values={{ name: memberName(currentOwner) }}
                  components={{ strong: <strong /> }}
                />
              </p>
            </AlertDescription>
          </Alert>

          <div className="space-y-3">
            <Label>
              {t("tenants.members.transfer.selectNewOwner")} <span className="text-destructive">*</span>
            </Label>

            <div className="relative">
              <Search className="absolute left-2 top-2.5 h-4 w-4 text-muted-foreground" />
              <Input
                placeholder={t("tenants.members.transfer.searchPlaceholder")}
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                className="pl-8"
              />
            </div>

            <div data-md-checkbox-sub-container className="border rounded-lg max-h-[300px] overflow-y-auto">
              {eligibleMembers.length === 0 && (
                <div className="text-center py-8 text-muted-foreground text-sm">
                  {t("tenants.members.transfer.noEligible")}
                </div>
              )}

              {eligibleMembers.length > 0 && filteredMembers.length === 0 && (
                <div className="text-center py-8 text-muted-foreground text-sm">
                  {t("tenants.members.transfer.noResults")}
                </div>
              )}

              {filteredMembers.length > 0 && (
                <div className="divide-y">
                  {filteredMembers.map((member: TenantMember) => (
                    // The checkbox is the control; the row only widens its click target.
                    <div
                      key={member.tenant_member_id}
                      role="presentation"
                      className={`flex items-start gap-3 p-3 hover:bg-accent/50 transition-colors cursor-pointer ${
                        selectedMemberId === member.tenant_member_id ? 'bg-accent' : ''
                      }`}
                      onClick={() => setSelectedMemberId(member.tenant_member_id)}
                    >
                      <Checkbox
                        id={member.tenant_member_id}
                        checked={selectedMemberId === member.tenant_member_id}
                        onCheckedChange={(checked) => {
                          setSelectedMemberId(checked ? member.tenant_member_id : "")
                        }}
                        disabled={isLoading}
                      />
                      <label
                        htmlFor={member.tenant_member_id}
                        className="flex-1 cursor-pointer"
                      >
                        <div className="flex items-center gap-2 mb-1">
                          <User className="h-4 w-4 text-muted-foreground" />
                          <span className="font-medium">{memberName(member)}</span>
                          <Badge variant="secondary" className="text-xs capitalize">
                            {member.role}
                          </Badge>
                        </div>
                        <div className="text-sm text-muted-foreground">{member.user.email}</div>
                        {member.user.username && member.user.username !== member.user.email && (
                          <div className="text-xs text-muted-foreground mt-0.5">
                            @{member.user.username}
                          </div>
                        )}
                      </label>
                    </div>
                  ))}
                </div>
              )}
            </div>

            {requireReason && (
              <div className="space-y-2">
                <Label htmlFor="transfer-reason">
                  {t("tenants.members.transfer.reason")} <span className="text-destructive">*</span>
                </Label>
                <Input
                  id="transfer-reason"
                  placeholder={t("tenants.members.transfer.reasonPlaceholder")}
                  value={reason}
                  onChange={(e) => setReason(e.target.value)}
                />
              </div>
            )}

            {selectedMember && (
              <p className="text-sm text-muted-foreground">
                <Trans
                  i18nKey="tenants.members.transfer.selectedSummary"
                  values={{ name: memberName(selectedMember) }}
                  components={{ strong: <strong /> }}
                />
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
            variant="destructive"
            onClick={handleSubmit}
            disabled={!selectedMemberId || isLoading || (requireReason && !reason.trim())}
            className="gap-2"
          >
            {isLoading ? (
              <>{t("tenants.members.transfer.transferring")}</>
            ) : (
              <>
                <ArrowRightLeft className="h-4 w-4" />
                {t("tenants.members.item.transferOwnership")}
              </>
            )}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
