import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { attachRolePolicy, detachRolePolicy, fetchPolicyRoles, fetchRolePolicies } from "@/services/api/role-policies"

const rolePoliciesKey = (roleId: string) => ["roles", roleId, "policies"] as const
const policyRolesKey = (policyId: string) => ["policies", policyId, "roles"] as const

// Both tabs render their own error state, so no toast as well (UIX-012).
export function useRolePolicies(roleId: string) {
  return useQuery({ queryKey: rolePoliciesKey(roleId), queryFn: () => fetchRolePolicies(roleId), enabled: !!roleId, meta: { silent: true } })
}

export function usePolicyRoles(policyId: string) {
  return useQuery({ queryKey: policyRolesKey(policyId), queryFn: () => fetchPolicyRoles(policyId), enabled: !!policyId, meta: { silent: true } })
}

function useRolePolicyChange(change: (roleId: string, policyId: string) => Promise<void>) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ roleId, policyId }: { roleId: string; policyId: string }) => change(roleId, policyId),
    onSuccess: (_, { roleId, policyId }) => {
      queryClient.invalidateQueries({ queryKey: rolePoliciesKey(roleId) })
      queryClient.invalidateQueries({ queryKey: policyRolesKey(policyId) })
    },
  })
}

export const useAttachRolePolicy = () => useRolePolicyChange(attachRolePolicy)
export const useDetachRolePolicy = () => useRolePolicyChange(detachRolePolicy)
