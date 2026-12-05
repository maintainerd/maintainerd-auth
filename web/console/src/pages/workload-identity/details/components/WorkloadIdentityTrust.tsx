import { ShieldCheck } from "lucide-react"
import { InformationCard } from "@/components/card"
import { InfoRow } from "./InfoRow"
import type { WorkloadIdentityFederation } from "@/services/api/workload-identity/types"
import { useTranslation } from "react-i18next"

interface WorkloadIdentityTrustProps {
  federation: WorkloadIdentityFederation
}

export function WorkloadIdentityTrust({ federation }: WorkloadIdentityTrustProps) {
  const { t } = useTranslation()
  return (
    <InformationCard
      title={t("workloadIdentity.details.tabs.trust")}
      icon={ShieldCheck}
      description={t("workloadIdentity.trust.description")}
    >
      <dl className="space-y-4">
        <InfoRow
          label={t("workloadIdentity.trust.issuer")}
          value={<span className="break-all font-mono">{federation.issuer_url}</span>}
        />
        <InfoRow
          label={t("workloadIdentity.trust.audience")}
          value={<span className="break-all font-mono">{federation.audience}</span>}
        />
        <InfoRow label={t("workloadIdentity.trust.subjectClaim")} value={<code>{federation.subject_claim}</code>} />
        <InfoRow
          label={t("workloadIdentity.trust.subjectPattern")}
          value={<span className="break-all font-mono">{federation.subject_pattern}</span>}
        />
      </dl>
    </InformationCard>
  )
}
