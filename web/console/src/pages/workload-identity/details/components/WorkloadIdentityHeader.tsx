import { formatRelative } from "@/lib/format"
import { useNavigate } from "react-router-dom"
import { Edit, Network } from "lucide-react"
import { Button } from "@maintainerd/maintainerd-ui"
import { DetailHead, StatusBadge, type DetailFact } from "@/components/details"
import { WorkloadIdentityActions } from "../../components/WorkloadIdentityActions"
import type { WorkloadIdentityFederation } from "@/services/api/workload-identity/types"
import { useCan } from "@/hooks/useAccess"
import { useTranslation } from "react-i18next"

interface WorkloadIdentityHeaderProps {
  federation: WorkloadIdentityFederation
  federationId: string
}

export function WorkloadIdentityHeader({
  federation,
  federationId,
}: WorkloadIdentityHeaderProps) {
  const navigate = useNavigate()
  const { t } = useTranslation()
  const mayUpdate = useCan("workload-identity-federation:update")

  const attributes: DetailFact[] = [
    {
      label: t("workloadIdentity.columns.created"),
      value: formatRelative(new Date(federation.created_at)),
    },
  ]

  return (
    <DetailHead
      icon={Network}
      title={federation.name}
      subtitle={federation.description || federation.issuer_url}
      badge={<StatusBadge status={federation.is_active ? "active" : "inactive"} />}
      attributes={attributes}
      actions={
        <div className="flex items-center gap-2">
          {mayUpdate && (
            <Button
              variant="outline"
              size="sm"
              onClick={() => navigate(`/workload-identity/${federationId}/edit`)}
            >
              <Edit className="mr-2 size-4" />
              {t("workloadIdentity.header.edit")}
            </Button>
          )}
          <WorkloadIdentityActions federation={federation} omitView />
        </div>
      }
    />
  )
}
