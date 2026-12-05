import { Link } from "react-router-dom"
import { Settings } from "lucide-react"
import { InformationCard } from "@/components/card"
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
 * Takes the already-loaded flow as a prop instead of re-fetching it: the details
 * page's DetailLayout only renders its children once the flow has resolved
 * successfully, so re-implementing loading/error states here would duplicate a
 * guarantee that already holds (and issue a second request for the same record).
 */
export function RegistrationFlowConfig({ flow }: RegistrationFlowConfigProps) {
  const { t } = useTranslation()
  const requiredFields = flow.required_fields ?? []

  return (
    <InformationCard
      title={t("registrationFlows.config.title")}
      description={t("registrationFlows.config.description")}
      icon={Settings}
    >
      <div className="space-y-4">
        <div className="space-y-1">
          <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
            {t("registrationFlows.config.emailVerification")}
          </p>
          <p className="text-sm">{flow.verification_required ? t("registrationFlows.config.required") : t("registrationFlows.config.notRequired")}</p>
          <p className="text-xs text-muted-foreground">
            <Trans
              i18nKey="registrationFlows.config.overrideNote"
              components={{ anchor: <Link to="/security?tab=registration" className="underline underline-offset-4" /> }}
            />
          </p>
        </div>
        <div className="space-y-1">
          <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
            {t("registrationFlows.config.requiredFields")}
          </p>
          <p className="text-sm">
            {requiredFields.length > 0
              ? requiredFields.map((field) => (isKnownField(field) ? t(FIELD_LABEL_KEYS[field]) : field)).join(", ")
              : t("registrationFlows.config.usernamePasswordOnly")}
          </p>
        </div>
      </div>
    </InformationCard>
  )
}
