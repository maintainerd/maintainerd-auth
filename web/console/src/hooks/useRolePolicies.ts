import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { attachRolePolicy, detachRolePolicy, fetchPolicyRoles, fetchRolePolicies } from "@/services/api/role-policies"

const rolePoliciesKey = (roleId: string) => ["roles", roleId, "policies"] as const
const policyRolesKey = (policyId: string) => ["policies", policyId, "roles"] as const

export function useRolePolicies(roleId: string) {
  return useQuery({ queryKey: rolePoliciesKey(roleId), queryFn: () => fetchRolePolicies(roleId), enabled: !!roleId })
}

export function usePolicyRoles(policyId: string) {
  return useQuery({ queryKey: policyRolesKey(policyId), queryFn: () => fetchPolicyRoles(policyId), enabled: !!policyId })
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
