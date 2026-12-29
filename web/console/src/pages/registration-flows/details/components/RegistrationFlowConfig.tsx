import { StepLine } from '@maintainerd/maintainerd-ui'
import { Link } from "react-router-dom"
import { InformationCard } from "@/components/card"
import { useCan } from "@/hooks/useAccess"
import type { RegistrationFlowDetail } from "@/services/api/registration-flows/types"
import { Trans, useTranslation } from "react-i18next"

interface RegistrationFlowConfigProps {
  flow: RegistrationFlowDetail
}

const FIELD_LABEL_KEYS = {
  fullname: "registrationFlows.config.fields.fullname",
  email: "registrationFlows.config.fields.email",
  phone: "registrationFlows.config.fields.phone",
} as const

const isKnownField = (field: string): field is keyof typeof FIELD_LABEL_KEYS => field in FIELD_LABEL_KEYS

/**
 * What a new person goes through, step by step (UIX-384).
 *
 * Takes the already-loaded flow as a prop instead of re-fetching it: the details
 * page's DetailLayout only renders its children once the flow has resolved
 * successfully, so re-implementing loading/error states here would duplicate a
 * guarantee that already holds (and issue a second request for the same record).
 */
export function RegistrationFlowConfig({ flow }: RegistrationFlowConfigProps) {
  const { t } = useTranslation()
  const mayReadClient = useCan("client:read")
  const requiredFields = flow.required_fields ?? []
  const app = flow.client ? flow.client.display_name || flow.client.name : t("registrationFlows.config.steps.yourApp")

  return (
    <InformationCard
      title={t("registrationFlows.config.title")}
      description={t("registrationFlows.config.description")}
    >
      <StepLine
        steps={[
          {
            title: t("registrationFlows.config.steps.open"),
            detail: flow.client && mayReadClient
              ? <Trans
                  i18nKey="registrationFlows.config.steps.openDetail"
                  values={{ app }}
                  components={{ anchor: <Link to={`/clients/${flow.client.client_id}`} className="font-medium text-foreground underline underline-offset-4" /> }}
                />
              : app,
          },
          {
            title: t("registrationFlows.config.steps.fill"),
            detail: requiredFields.length > 0
              ? t("registrationFlows.config.steps.fields", {
                  fields: requiredFields.map((field) => (isKnownField(field) ? t(FIELD_LABEL_KEYS[field]) : field)).join(", "),
                })
              : t("registrationFlows.config.usernamePasswordOnly"),
          },
          {
            title: t("registrationFlows.config.emailVerification"),
            detail: flow.verification_required ? t("registrationFlows.config.required") : t("registrationFlows.config.notRequired"),
            isOff: !flow.verification_required,
          },
          { title: t("registrationFlows.config.steps.roles"), detail: t("registrationFlows.config.steps.rolesDetail") },
          { title: t("registrationFlows.config.steps.land", { app }), detail: t("registrationFlows.config.steps.landDetail") },
        ]}
      />
      <p className="-mx-6 -mb-6 mt-6 border-t px-6 py-3.5 text-sm text-muted-foreground">
        <Trans
          i18nKey="registrationFlows.config.overrideNote"
          components={{ anchor: <Link to="/security?tab=registration" className="underline underline-offset-4" /> }}
        />
      </p>
    </InformationCard>
  )
}
