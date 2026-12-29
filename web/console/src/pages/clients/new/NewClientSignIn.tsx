import { useFormContext } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { FormSwitchField } from "@/components/form"
import { FormScopeField } from "@/components/inputs"
import { FieldError } from "@maintainerd/maintainerd-ui"
import type { ClientFormData } from "@/lib/validations"
import { useClientUriList } from "../form/useClientUriList"
import type { ClientTypeCapability } from "../form/clientTypeConfig"
import { UriListField } from "../form/UriListField"
import { useSetClientField } from "../form/useClientForm"

/** The addresses people come back to, and how they may get an account. */
export function NewClientSignIn({ capability, disabled }: { capability: ClientTypeCapability; disabled: boolean }) {
  const { t } = useTranslation()
  const { watch, formState: { errors } } = useFormContext<ClientFormData>()
  const set = useSetClientField()
  const uriList = useClientUriList()
  const redirectUris = uriList("redirectUris")
  const logoutUrls = uriList("allowedLogoutUrls")
  const origins = uriList("corsAllowedOrigins")
  return (
    <div className="space-y-6">
      <div className="space-y-2">
        <UriListField label={t("clients.wizard.signIn.redirect")} description={t("clients.wizard.signIn.redirectDescription")} placeholder={t("clients.form.uris.redirect.placeholder")} addLabel={t("clients.wizard.signIn.add")} disabled={disabled} {...redirectUris} />
        {errors.redirectUris?.message && <FieldError>{errors.redirectUris.message}</FieldError>}
      </div>
      <div className="grid items-start gap-x-4.5 gap-y-6 sm:grid-cols-2">
        <UriListField label={t("clients.wizard.signIn.logout")} description={t("clients.wizard.signIn.logoutDescription")} placeholder={t("clients.form.uris.logout.placeholder")} addLabel={t("clients.wizard.signIn.add")} disabled={disabled} {...logoutUrls} />
        {capability.showCors && (
          <UriListField label={t("clients.wizard.signIn.origin")} description={t("clients.wizard.signIn.originDescription")} placeholder={t("clients.form.origins.placeholder")} addLabel={t("clients.wizard.signIn.add")} disabled={disabled} {...origins} />
        )}
      </div>
      <div className="divide-y rounded-lg border *:px-5 *:py-4">
        <FormSwitchField id="allow-registration" label={t("clients.wizard.signIn.registration")} description={t("clients.wizard.signIn.registrationDescription")} checked={watch("allowRegistration")} onCheckedChange={(checked) => set("allowRegistration", checked)} disabled={disabled} />
        <FormSwitchField id="allow-magic-link" label={t("clients.wizard.signIn.magicLink")} description={t("clients.wizard.signIn.magicLinkDescription")} checked={watch("allowMagicLink")} onCheckedChange={(checked) => set("allowMagicLink", checked)} disabled={disabled} />
      </div>
    </div>
  )
}

/** What a job or service may ask for. No person signs in to it, so it has no addresses. */
export function NewClientAccess({ disabled }: { disabled: boolean }) {
  const { t } = useTranslation()
  const { watch, formState: { errors } } = useFormContext<ClientFormData>()
  const set = useSetClientField()
  return (
    <FormScopeField
      label={t("clients.form.oauth.scopes")}
      placeholder={t("clients.form.oauth.scopesPlaceholder")}
      description={t("clients.form.oauth.scopesDescription")}
      value={watch("allowedScopes")}
      onValueChange={(value) => set("allowedScopes", value)}
      error={errors.allowedScopes?.message}
      disabled={disabled}
    />
  )
}
