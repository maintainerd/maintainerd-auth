import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Shield } from "lucide-react"
import { InformationCard } from "@/components/card"
import { EmptyState, ListingItemCard } from "@/components/details"
import { SystemBadge } from "@/components/badges"
import { usePolicyRoles } from "@/hooks/useRolePolicies"
import { ListSkeleton } from "@maintainerd/maintainerd-ui"

/** The roles a policy is attached to (IAM-008, UIX-007). Changed from the role's page. */
export function PolicyRolesTab({ policyId }: { policyId: string }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { data: roles, isLoading, isError } = usePolicyRoles(policyId)

  return (
    <InformationCard title={t("policies.rolesTab.title")} description={t("policies.rolesTab.description")} icon={Shield}>
      <div className="space-y-2">
        {isLoading && <ListSkeleton label={t("components.loadingScreen.loading")} />}
        {isError && <EmptyState icon={Shield} title={t("policies.rolesTab.loadFailedTitle")} description={t("policies.rolesTab.loadFailedDescription")} />}
        {roles?.length === 0 && (
          <EmptyState icon={Shield} title={t("policies.rolesTab.emptyTitle")} description={t("policies.rolesTab.emptyDescription")} />
        )}
        {roles?.map((role) => (
          <ListingItemCard key={role.role_id} icon={Shield}>
            <button
              type="button"
              className="min-w-0 space-y-1 text-left"
              onClick={() => navigate(`/roles/${role.role_id}?tab=policies`, { state: { from: `/policies/${policyId}`, backLabel: t("policies.details.backToPolicyDetails") } })}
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
