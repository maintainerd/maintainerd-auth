import { KeyRound } from "lucide-react"
import { Badge } from "@maintainerd/maintainerd-ui"
import { InformationCard } from "@/components/card"
import { InfoRow } from "./InfoRow"
import type { WorkloadIdentityFederation } from "@/services/api/workload-identity/types"
import { useTranslation } from "react-i18next"

interface WorkloadIdentityIssuedTokenProps {
  federation: WorkloadIdentityFederation
}

export function WorkloadIdentityIssuedToken({ federation }: WorkloadIdentityIssuedTokenProps) {
  const { t } = useTranslation()
  const mappingEntries = Object.entries(federation.attribute_mapping ?? {})
  const scopes = federation.allowed_scopes ?? []

  return (
    <InformationCard
      title={t("workloadIdentity.issuedToken.title")}
      icon={KeyRound}
      description={t("workloadIdentity.issuedToken.description")}
    >
      <dl className="space-y-4">
        <InfoRow
          label={t("workloadIdentity.issuedToken.allowedScopes")}
          value={
            scopes.length === 0 ? (
              <span className="text-muted-foreground">
                {t("workloadIdentity.issuedToken.noScopes")}
              </span>
            ) : (
              <div className="flex flex-wrap gap-1">
                {scopes.map((scope) => (
                  <Badge key={scope} variant="secondary" className="text-xs">
                    {scope}
                  </Badge>
                ))}
              </div>
            )
          }
        />
        <InfoRow
          label={t("workloadIdentity.mapping.label")}
          value={
            mappingEntries.length === 0 ? (
              <span className="text-muted-foreground">
                {t("workloadIdentity.issuedToken.noMapping")}
              </span>
            ) : (
              <div className="space-y-1">
                {mappingEntries.map(([externalClaim, tokenClaim]) => (
                  <div key={externalClaim} className="font-mono text-xs">
                    {externalClaim} <span aria-hidden="true">&rarr;</span> {tokenClaim}
                  </div>
                ))}
              </div>
            )
          }
        />
      </dl>
    </InformationCard>
  )
}
