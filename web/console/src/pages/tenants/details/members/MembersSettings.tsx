import { useEffect, useMemo, useState } from "react"
import { AlertCircle, Users, Search, Plus, Mail } from "lucide-react"
import { Input, Button, ListSkeleton } from "@maintainerd/maintainerd-ui"
import { InformationCard } from "@/components/card"
import { DataTablePagination } from "@/components/data-table"
import { DeleteConfirmationDialog } from "@/components/dialog"
import { EmptyState } from "@/components/details"
import { MemberItem } from "./MemberItem"
import { AddMemberDialog } from "./AddMemberDialog"
import { TransferOwnershipDialog } from "./TransferOwnershipDialog"
import { useTenantMembers, useDeleteTenantMember, useMemberPermissions } from "@/hooks/useTenantMembers"
import { InviteMemberDialog, UpdateMemberRoleDialog } from "./MemberRoleDialogs"
import { useDebouncedSearch } from "@/hooks/useDebouncedSearch"
import { useToast } from "@/hooks/useToast"
import { errorKind } from "@/services/api/errors"
import { useTenant } from '@/hooks/useTenant'
import type { TenantMember } from "@/services/api/tenants/members"
import { useTranslation } from "react-i18next"
import {
  getCoreRowModel,
  useReactTable,
  type PaginationState,
} from "@tanstack/react-table"

interface MembersSettingsProps {
  tenantId?: string
  isSystemTenant?: boolean
}

export function MembersSettings({ tenantId: propTenantId, isSystemTenant }: MembersSettingsProps = {}) {
  const { currentTenant } = useTenant()
  const tenantId = propTenantId || currentTenant?.tenant_id || ''
  
  // The server searches: the page in view is not the whole list (TEN-031).
  const { searchInput, debouncedValue: search, handleSearchChange, handleKeyDown } = useDebouncedSearch()
  const [addMemberDialogOpen, setAddMemberDialogOpen] = useState(false)
  const [inviteOpen, setInviteOpen] = useState(false)
  const [roleMember, setRoleMember] = useState<TenantMember | null>(null)
  // Who may do what here, from the caller's own member role (UIX-008).
  const perms = useMemberPermissions(tenantId)
  const [transferOwnershipDialog, setTransferOwnershipDialog] = useState<{
    open: boolean
    owner: TenantMember | null
  }>({
    open: false,
    owner: null
  })
  const [deleteMemberDialog, setDeleteMemberDialog] = useState<{
    open: boolean
    memberId: string | null
    memberName: string | null
    username: string | null
  }>({
    open: false,
    memberId: null,
    memberName: null,
    username: null
  })
  const [pagination, setPagination] = useState<PaginationState>({
    pageIndex: 0,
    pageSize: 10,
  })

  // A search starts on its first page.
  useEffect(() => setPagination((p) => ({ ...p, pageIndex: 0 })), [search])

  const { data, isLoading, error } = useTenantMembers(tenantId, {
    limit: pagination.pageSize,
    page: pagination.pageIndex + 1,
    search: search || undefined,
    sort_by: 'created_at',
    sort_order: 'desc'
  })
  const deleteMemberMutation = useDeleteTenantMember(tenantId)
  const { showSuccess, showError } = useToast()
  const { t } = useTranslation()

  // A caller who is not a member of the tenant they are administering is refused
  // the list (403): say why, instead of "failed to load" (UIX-257).
  const notAMember = !!error && errorKind(error) === "forbidden"

  // Create a simple table instance for pagination
  const columns = useMemo(() => [], [])
  const tableData = data?.data?.rows || []

  const table = useReactTable({
    data: tableData,
    columns,
    // Server-side pagination: the page count has to come from the server's
    // total_pages. Deriving it from tableData.length only ever sees the rows of
    // the CURRENT page, so a full page always computed to 1 page and every
    // member past the first page was unreachable.
    pageCount: data?.data?.total_pages ?? 0,
    state: {
      pagination,
    },
    onPaginationChange: setPagination,
    getCoreRowModel: getCoreRowModel(),
    manualPagination: true,
  })

  // Handle delete member
  const handleDeleteMember = async () => {
    if (!deleteMemberDialog.memberId) return

    try {
      await deleteMemberMutation.mutateAsync(deleteMemberDialog.memberId)
      showSuccess(t("tenants.members.settings.removed"))
      setDeleteMemberDialog({ open: false, memberId: null, memberName: null, username: null })
    } catch (error) {
      showError(error)
    }
  }

  return (
    <>
      <InformationCard
        title={t("tenants.members.settings.title")}
        description={t("tenants.members.settings.description")}
        icon={Users}
      >
        <div className="space-y-4">
          {/* Search filter and Add button */}
          <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between sm:gap-4">
            <div className="relative w-full max-w-sm">
              <Search className="absolute left-2 top-2.5 h-4 w-4 text-muted-foreground" />
              <Input
                placeholder={t("tenants.members.settings.searchPlaceholder")}
                aria-label={t("tenants.members.settings.searchPlaceholder")}
                value={searchInput}
                onChange={(e) => handleSearchChange(e.target.value)}
                onKeyDown={handleKeyDown}
                className="pl-8"
              />
            </div>
            {perms.canManageMembers && (
              <div className="flex gap-2">
                <Button size="sm" variant="outline" className="gap-2" onClick={() => setInviteOpen(true)}>
                  <Mail className="h-4 w-4" />
                  {t("tenants.members.settings.invite")}
                </Button>
                <Button size="sm" className="gap-2" onClick={() => setAddMemberDialogOpen(true)}>
                  <Plus className="h-4 w-4" />
                  {t("tenants.members.add.submit")}
                </Button>
              </div>
            )}
          </div>

          {/* Horizontal line */}
          <div className="border-t" />

          {/* Scrollable content area */}
          <div className="max-h-[600px] overflow-y-auto pr-2">
            {isLoading && <ListSkeleton label={t("components.loadingScreen.loading")} />}

            {error && (
              <EmptyState
                icon={AlertCircle}
                title={notAMember ? t("tenants.members.settings.notMemberTitle") : t("tenants.members.settings.loadErrorTitle")}
                description={notAMember ? t("tenants.members.settings.notMemberDescription") : t("tenants.members.settings.loadErrorDescription")}
              />
            )}

            {!error && !isLoading && tableData.length === 0 && (
              <EmptyState
                icon={Users}
                title={search ? t("tenants.members.settings.noResultsTitle") : perms.needsOwner ? t("tenants.members.settings.noOwnerTitle") : t("tenants.members.settings.emptyTitle")}
                description={search ? t("tenants.members.settings.noResultsDescription") : perms.needsOwner ? t("tenants.members.settings.noOwnerDescription") : t("tenants.members.settings.emptyDescription")}
              />
            )}

            {tableData.length > 0 && (
              <div className="space-y-2">
                {tableData.map((member: TenantMember) => {
                  const isOwner = member.role === 'owner'
                  // The root tenant's owner is fixed (MTN-011); only the owner
                  // or root IT transfers or re-roles (TEN-003).
                  const canTransfer = isOwner && !isSystemTenant && perms.canChangeRoles
                  return (
                    <MemberItem
                      key={member.tenant_member_id}
                      member={member}
                      onUpdateRole={!isOwner && perms.canChangeRoles ? () => setRoleMember(member) : undefined}
                      onTransferOwnership={canTransfer ? () =>
                        setTransferOwnershipDialog({
                          open: true,
                          owner: member
                        })
                      : undefined}
                      onDelete={isOwner || !perms.canManageMembers ? undefined : (memberId, memberName) =>
                        setDeleteMemberDialog({
                          open: true,
                          memberId,
                          memberName,
                          username: member.user.username
                        })
                      }
                    />
                  )
                })}
              </div>
            )}
          </div>

          {/* Pagination controls */}
          {data && data.data && data.data.rows && data.data.rows.length > 0 && (
            <div className="pt-4 border-t">
              <DataTablePagination table={table} rowCount={data.data.total} />
            </div>
          )}
        </div>
      </InformationCard>

      {/* Add Member Dialog */}
      <AddMemberDialog
        open={addMemberDialogOpen}
        onOpenChange={setAddMemberDialogOpen}
        tenantId={tenantId}
        canAssignOwner={perms.canAssignOwner}
        canMakeAdmin={perms.canChangeRoles}
      />
      <InviteMemberDialog tenantId={tenantId} canInviteOwner={perms.needsOwner} canMakeAdmin={perms.canChangeRoles} open={inviteOpen} onOpenChange={setInviteOpen} />
      <UpdateMemberRoleDialog tenantId={tenantId} member={roleMember} onOpenChange={(open) => { if (!open) setRoleMember(null) }} />

      {/* Transfer Ownership Dialog */}
      {transferOwnershipDialog.owner && (
        <TransferOwnershipDialog
          open={transferOwnershipDialog.open}
          onOpenChange={(open) => {
            if (!open) {
              setTransferOwnershipDialog({ open: false, owner: null })
            }
          }}
          tenantId={tenantId}
          currentOwner={transferOwnershipDialog.owner}
          requireReason={perms.reassignNeedsReason}
        />
      )}

      {/* Delete Member Dialog */}
      <DeleteConfirmationDialog
        open={deleteMemberDialog.open}
        onOpenChange={(open) => {
          if (!open) {
            setDeleteMemberDialog({ open: false, memberId: null, memberName: null, username: null })
          }
        }}
        onConfirm={handleDeleteMember}
        title={t("tenants.members.item.remove")}
        confirmLabel={t("tenants.members.item.remove")}
        description={
          deleteMemberDialog.memberName
            ? t("tenants.members.settings.removeNamed", { name: deleteMemberDialog.memberName })
            : t("tenants.members.settings.removeUnnamed")
        }
        confirmationText={t("tenants.members.settings.removeConfirmation")}
        itemName={deleteMemberDialog.username || ""}
        isDeleting={deleteMemberMutation.isPending}
      />
    </>
  )
}
