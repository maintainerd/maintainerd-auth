import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import {
  fetchTenantMembers,
  addTenantMember,
  updateTenantMemberRole,
  deleteTenantMember,
  transferTenantOwnership,
  inviteTenantMember,
} from '@/services/api/tenants/members'
import type { TenantMembersListParams } from '@/services/api/tenants/members'
import { useAuth } from '@/hooks/useAuth'
import { useTenant } from '@/hooks/useTenant'
import { useCan } from '@/hooks/useAccess'
import { readRights } from '@/hooks/useFreshRights'

export function useTenantMembers(tenantId: string, params: TenantMembersListParams = {}) {
  return useQuery({
    queryKey: ['tenant-members', tenantId, params],
    queryFn: () => fetchTenantMembers(tenantId, params),
    enabled: !!tenantId,
    meta: { silent: true }, // the list says itself who may see the members
  })
}

export function useAddTenantMember(tenantId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ user_id, role }: { user_id: string; role: 'owner' | 'admin' | 'member' }) =>
      addTenantMember(tenantId, user_id, role),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['tenant-members', tenantId] })
    },
  })
}

export function useUpdateTenantMemberRole(tenantId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ tenant_member_id, role }: { tenant_member_id: string; role: 'owner' | 'admin' | 'member' }) =>
      updateTenantMemberRole(tenantId, tenant_member_id, role),
    onSuccess: () => {
      // Only invalidate tenant-members query, not tenant query
      queryClient.invalidateQueries({ queryKey: ['tenant-members', tenantId] })
    },
  })
}

export function useDeleteTenantMember(tenantId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (tenant_member_id: string) => deleteTenantMember(tenantId, tenant_member_id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['tenant-members', tenantId] })
    },
  })
}

export function useTransferTenantOwnership(tenantId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ memberId, reason }: { memberId: string; reason?: string }) =>
      transferTenantOwnership(tenantId, memberId, reason),
    onSuccess: async () => {
      // An owner who gave the tenant away may no longer read its members. Their
      // page closes first, on the redraw that the new rights cause; reloading its
      // list before that answered "Insufficient permissions".
      await readRights(queryClient)
      setTimeout(() => queryClient.invalidateQueries({ queryKey: ['tenant-members', tenantId] }))
    },
  })
}

export function useInviteTenantMember(tenantId: string) {
  return useMutation({
    mutationFn: ({ email, role }: { email: string; role: 'owner' | 'admin' | 'member' }) =>
      inviteTenantMember(tenantId, email, role),
  })
}

/** Gives a tenant that was just created its first owner: an invitation, or someone with an account. */
export function useSetFirstOwner() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: async ({ tenantId, email, userId }: { tenantId: string; email?: string; userId?: string }) => {
      if (email) await inviteTenantMember(tenantId, email, 'owner')
      else if (userId) await addTenantMember(tenantId, userId, 'owner')
    },
    onSuccess: (_, { tenantId }) => {
      queryClient.invalidateQueries({ queryKey: ['tenant-members', tenantId] })
    },
  })
}

/**
 * What the signed-in caller may do with this tenant's members, mirroring the
 * backend (TEN-003, MTN-007, UIX-257, UIX-269). Every write needs tenant:update.
 * Root IT (the root tenant's console) manages any OTHER tenant; on its own tenant
 * the caller is judged like everyone else, by membership
 * (authorizeTenantManagement), so the caller's own member role decides.
 */
export function useMemberPermissions(tenantId: string) {
  const viewerId = useAuth().account?.user_id
  const currentTenant = useTenant().currentTenant
  const canUpdate = useCan('tenant:update')
  const rootIT = (currentTenant?.is_system ?? false) && tenantId !== currentTenant?.tenant_id
  const { data: owners } = useTenantMembers(tenantId, { role: 'owner', limit: 1 })
  const { data: admins } = useTenantMembers(tenantId, { role: 'admin', limit: 100 })
  const isOwner = !!viewerId && (owners?.data?.rows ?? []).some((m) => m.user.user_id === viewerId)
  const isAdmin = !!viewerId && (admins?.data?.rows ?? []).some((m) => m.user.user_id === viewerId)
  return {
    rootIT,
    isOwner,
    /** Add, invite and remove members: the owner, an admin, or root IT. */
    canManageMembers: canUpdate && (rootIT || isOwner || isAdmin),
    /** Change a member's role, make an admin (MTN-024) and transfer ownership: the owner or root IT. */
    canChangeRoles: canUpdate && (rootIT || isOwner),
    /** Only root IT assigns an owner directly. */
    canAssignOwner: canUpdate && rootIT,
    /** Root IT is looking at a tenant that waits for its first owner (TEN-031). */
    needsOwner: canUpdate && rootIT && owners?.data?.rows?.length === 0,
    /** Root IT reassigning someone else's tenant must give a reason. */
    reassignNeedsReason: rootIT && !isOwner,
  }
}
