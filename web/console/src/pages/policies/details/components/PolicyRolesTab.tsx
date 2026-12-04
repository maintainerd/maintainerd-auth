import { useNavigate } from "react-router-dom"
import { Shield } from "lucide-react"
import { InformationCard } from "@/components/card"
import { EmptyState, ListSkeleton, ListingItemCard } from "@/components/details"
import { SystemBadge } from "@/components/badges"
import { usePolicyRoles } from "@/hooks/useRolePolicies"

/** The roles a policy is attached to (IAM-008, UIX-007). Changed from the role's page. */
export function PolicyRolesTab({ policyId }: { policyId: string }) {
  const navigate = useNavigate()
  const { data: roles, isLoading, isError } = usePolicyRoles(policyId)

  return (
    <InformationCard title="Attached Roles" description="Roles whose users are principals of this policy" icon={Shield}>
      <div className="space-y-2">
        {isLoading && <ListSkeleton />}
        {isError && <EmptyState icon={Shield} title="Couldn't load the roles" description="Try again in a moment." />}
        {roles?.length === 0 && (
          <EmptyState icon={Shield} title="No roles" description="Attach this policy from a role's Policies tab." />
        )}
        {roles?.map((role) => (
          <ListingItemCard key={role.role_id} icon={Shield}>
            <button
              type="button"
              className="min-w-0 space-y-1 text-left"
              onClick={() => navigate(`/roles/${role.role_id}?tab=policies`, { state: { from: `/policies/${policyId}`, backLabel: "Back to Policy Details" } })}
            >
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-sm font-medium">{role.name}</span>
                <SystemBadge isSystem={role.is_system} />
              </div>
              {role.description && <p className="text-sm text-muted-foreground">{role.description}</p>}
            </button>
          </ListingItemCard>
        ))}
      </div>
    </InformationCard>
  )
}
