import { AppWindow, Network, ShieldCheck } from "lucide-react"
import { Link } from "react-router-dom"
import { Trans, useTranslation } from "react-i18next"
import { Card, CardContent, FlowSteps } from "@maintainerd/maintainerd-ui"
import { useCan } from "@/hooks/useAccess"
import { useClient } from "@/hooks/useClients"
import type { WorkloadIdentityFederation } from "@/services/api/workload-identity/types"

/** The issuer host identifies the trusted platform; the scheme is always https. */
function issuerHost(issuerUrl: string): string {
  try {
    return new URL(issuerUrl).host
  } catch {
    return issuerUrl
  }
}

/** Which outside token is let in, on what conditions, and what it may act as (UIX-384). */
export function WorkloadIdentityTrust({ federation }: { federation: WorkloadIdentityFederation }) {
  const { t } = useTranslation()
  // Asking without the permission would only raise an error message.
  const mayReadClient = useCan("client:read")
  const { data: client } = useClient(mayReadClient ? federation.client_id : "")
  const app = client?.display_name || client?.name || federation.client_id

  return (
    <Card>
      <CardContent>
        <FlowSteps
          label={t("workloadIdentity.details.tabs.trust")}
          steps={[
            {
              icon: Network,
              label: t("workloadIdentity.trust.from"),
              title: issuerHost(federation.issuer_url),
              content: <Fact name={t("workloadIdentity.trust.issuer")} value={federation.issuer_url} />,
            },
            {
              icon: ShieldCheck,
              label: t("workloadIdentity.trust.when"),
              title: t("workloadIdentity.trust.bothMatch"),
              isMain: true,
              content: (
                <>
                  <Fact name={t("workloadIdentity.trust.subjectOf", { claim: federation.subject_claim || "sub" })} value={federation.subject_pattern} />
                  <Fact name={t("workloadIdentity.trust.audience")} value={federation.audience} />
                </>
              ),
            },
            {
              icon: AppWindow,
              label: t("workloadIdentity.trust.actsAs"),
              title: mayReadClient ? <Link to={`/clients/${federation.client_id}`} className="hover:underline">{app}</Link> : app,
              content: <p className="text-[13px] text-muted-foreground">{t("workloadIdentity.trust.actsAsDetail")}</p>,
            },
          ]}
        />
        <p className="-mx-6 -mb-6 mt-6 border-t px-6 py-3.5 text-sm text-muted-foreground">
          <Trans i18nKey="workloadIdentity.trust.description" />
        </p>
      </CardContent>
    </Card>
  )
}

function Fact({ name, value }: { name: string; value: string }) {
  return (
    <p className="text-[13px] text-muted-foreground">
      {name}
      <code className="mt-0.5 block w-fit max-w-full rounded-md border bg-muted/40 px-2 py-0.5 text-xs text-foreground [overflow-wrap:anywhere]">{value}</code>
    </p>
  )
}
