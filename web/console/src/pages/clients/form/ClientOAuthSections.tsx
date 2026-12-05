import { Trans, useTranslation } from "react-i18next"
import { useFormContext } from "react-hook-form"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Label } from "@/components/ui/label"
import {
  FormInputField,
  FormCheckboxField,
  FormSelectField,
  FormTextareaField,
  type SelectOption,
} from "@/components/form"
import { FormScopeField, FormSwitchSubContainer, FormUrlField } from "@/components/inputs"
import { useBrandings } from "@/hooks/useBranding"
import { useServices } from "@/hooks/useServices"
import type { ClientFormData } from "@/lib/validations"
import type { ClientType } from "@/services/api/clients/types"
import { localizeOptions, type ClientTypeCapability } from "./clientTypeConfig"
import {
  ID_TOKEN_ALG_INHERIT,
  NO_BRANDING,
  NO_SERVICE,
  REQUIRED_ACR_INHERIT,
  useSetClientField,
} from "./useClientForm"

const ID_TOKEN_ALGS = ["RS256", "PS256"]

// A code sample of the expected JWK Set shape, not copy.
const JWKS_PLACEHOLDER = '{\n  "keys": [\n    { "kty": "RSA", "kid": "...", "n": "...", "e": "AQAB" }\n  ]\n}'


/** OAuth flow, tokens, keys, service identity, logout and step-up cards of the client form (UIX-016). */
export function ClientOAuthSections({
  capability,
  clientType,
  isLoading,
  isSystemClient,
}: {
  capability: ClientTypeCapability
  clientType: ClientType
  isLoading: boolean
  isSystemClient: boolean
}) {
  const { t } = useTranslation()
  const { watch, formState: { errors } } = useFormContext<ClientFormData>()
  const values = watch()
  const set = useSetClientField()
  const idTokenAlgOptions: SelectOption[] = [
    { value: ID_TOKEN_ALG_INHERIT, label: t("clients.form.inheritTenantDefault") },
    ...ID_TOKEN_ALGS.map((alg) => ({ value: alg, label: alg })),
  ]
  const requiredAcrOptions: SelectOption[] = [
    { value: REQUIRED_ACR_INHERIT, label: t("clients.form.inheritTenantDefault") },
    { value: "1", label: t("clients.information.acr1") },
    { value: "2", label: t("clients.form.stepUp.acr2Option") },
  ]
  const { data: brandings } = useBrandings()
  const brandingOptions: SelectOption[] = [
    { value: NO_BRANDING, label: t("clients.form.brandingDefault") },
    ...(brandings ?? []).map((b) => ({
      value: b.branding_id,
      label: b.is_active ? t("clients.form.brandingActive", { name: b.name }) : b.name,
    })),
  ]
  // The service this client authenticates AS. Only meaningful for m2m: binding is
  // what makes the token carry `svc`, the principal the policy bundle resolves.
  const { data: servicesData } = useServices({ page: 1, limit: 100 })
  const serviceOptions: SelectOption[] = [
    { value: NO_SERVICE, label: t("clients.form.serviceIdentity.none") },
    ...(servicesData?.rows ?? []).map((service: { service_id: string; name: string; display_name?: string }) => ({
      value: service.service_id,
      label: service.display_name || service.name,
    })),
  ]
  const {
    grantTypes,
    responseTypes,
    tokenEndpointAuthMethod,
    allowedScopes,
    requireConsent,
    pkceRequired,
    accessTokenLifetime,
    refreshTokenLifetime,
    allowRegistration,
    allowMagicLink,
    brandingId,
    refreshTokenRotation,
    multiResourceRefreshToken,
    serviceId,
    dpopRequired,
    backchannelLogoutUri,
    frontchannelLogoutUri,
    backchannelLogoutSessionRequired,
    jwks,
    jwksUri,
    requiredAcr,
    idTokenAlg,
    sessionIdleTimeout,
    sessionAbsoluteTimeout,
  } = values
  const toggle = (name: "grantTypes" | "responseTypes", value: string) => {
    const selected = values[name]
    set(name, selected.includes(value) ? selected.filter((item) => item !== value) : [...selected, value])
  }
  const pkceForced = capability.pkce === "required"
  // Shown for private_key_jwt (which cannot authenticate without keys) and whenever
  // keys are already registered, so they stay visible and removable.
  const showClientKeysCard =
    tokenEndpointAuthMethod === "private_key_jwt" || !!jwks.trim() || !!jwksUri.trim()

  return (
    <>
      {/* OAuth Flow Configuration */}
      <Card>
        <CardHeader>
          <CardTitle className="text-base">{t("clients.form.oauth.title")}</CardTitle>
          <p className="text-sm text-muted-foreground">
            {t("clients.form.oauth.description")}
          </p>
        </CardHeader>
        <CardContent className="space-y-6">
          <div className="space-y-3">
            <div>
              <Label>{t("clients.form.oauth.grantTypes")}</Label>
              <p className="text-xs text-muted-foreground">
                {t("clients.form.oauth.grantTypesDescription")}
              </p>
            </div>
            <div className="grid gap-3 md:grid-cols-3">
              {localizeOptions(capability.grantTypeOptions).map((option) => (
                <FormCheckboxField
                  key={option.value}
                  id={`grant-${option.value}`}
                  label={option.label}
                  checked={grantTypes.includes(option.value)}
                  onCheckedChange={() => toggle("grantTypes", option.value)}
                  disabled={isSystemClient || isLoading}
                />
              ))}
            </div>
          </div>

          {capability.showResponseTypes && (
            <div className="space-y-3">
              <div>
                <Label>{t("clients.form.oauth.responseTypes")}</Label>
                <p className="text-xs text-muted-foreground">
                  {t("clients.form.oauth.responseTypesDescription")}
                </p>
              </div>
              <div className="grid gap-3 md:grid-cols-3">
                <FormCheckboxField
                  id="response-code"
                  label={t("clients.form.oauth.code")}
                  checked={responseTypes.includes("code")}
                  onCheckedChange={() => toggle("responseTypes", "code")}
                  disabled={isSystemClient || isLoading}
                />
              </div>
            </div>
          )}

          <FormSelectField
            label={t("clients.form.oauth.authMethod")}
            placeholder={t("clients.form.oauth.authMethodPlaceholder")}
            options={localizeOptions(capability.authMethodOptions)}
            value={tokenEndpointAuthMethod}
            onValueChange={(value) => set("tokenEndpointAuthMethod", value)}
            error={errors.tokenEndpointAuthMethod?.message}
            disabled={isSystemClient || isLoading || capability.isPublic}
            description={capability.isPublic
              ? t("clients.form.oauth.authMethodPublic")
              : t("clients.form.oauth.authMethodConfidential")}
            required
          />

          <FormScopeField
            label={t("clients.form.oauth.scopes")}
            placeholder={t("clients.form.oauth.scopesPlaceholder")}
            value={allowedScopes}
            onValueChange={(value) => set("allowedScopes", value)}
            error={errors.allowedScopes?.message}
            disabled={isSystemClient || isLoading}
            description={t("clients.form.oauth.scopesDescription")}
          />

          <div className="grid gap-4 md:grid-cols-2">
            <FormSwitchSubContainer
              id="requireConsent"
              label={t("clients.form.oauth.requireConsent")}
              description={t("clients.form.oauth.requireConsentDescription")}
              checked={requireConsent}
              onCheckedChange={(checked) => set("requireConsent", checked)}
              disabled={isSystemClient || isLoading}
            />

            <div data-md-listing-nested className="rounded-md border p-4">
              <FormSelectField
                label={t("clients.form.oauth.branding")}
                placeholder={t("clients.form.oauth.brandingPlaceholder")}
                options={brandingOptions}
                value={brandingId}
                onValueChange={(value) => set("brandingId", value)}
                disabled={isLoading}
                description={t("clients.form.oauth.brandingDescription")}
              />
            </div>

            <FormSwitchSubContainer
              id="allow-registration"
              label={t("clients.header.allowRegistration")}
              description={t("clients.form.oauth.allowRegistrationDescription")}
              checked={allowRegistration}
              onCheckedChange={(checked) => set("allowRegistration", checked)}
              disabled={isLoading}
            />

            <FormSwitchSubContainer
              id="allow-magic-link"
              label={t("clients.form.oauth.magicLink")}
              description={t("clients.form.oauth.magicLinkDescription")}
              checked={allowMagicLink}
              onCheckedChange={(checked) => set("allowMagicLink", checked)}
              disabled={isLoading}
            />

            {capability.pkce !== "none" && (
              <FormSwitchSubContainer
                id="pkceRequired"
                label={t("clients.information.requirePkce")}
                description={pkceForced
                  ? t("clients.form.oauth.pkceForced")
                  : t("clients.form.oauth.pkceOptional")}
                checked={pkceForced ? true : pkceRequired}
                onCheckedChange={(checked) => set("pkceRequired", checked)}
                disabled={pkceForced || isSystemClient || isLoading}
              />
            )}
          </div>
        </CardContent>
      </Card>

      {/* Token Configuration */}
      <Card>
        <CardHeader>
          <CardTitle className="text-base">{t("clients.form.tokens.title")}</CardTitle>
          <p className="text-sm text-muted-foreground">
            {t("clients.form.tokens.description")}
          </p>
        </CardHeader>
        <CardContent className="space-y-6">
          <div className="grid gap-4 md:grid-cols-2">
            <FormInputField
              label={t("clients.form.tokens.accessLifetime")}
              type="number"
              min={300}
              max={86400}
              value={accessTokenLifetime}
              onChange={(e) => set("accessTokenLifetime", parseInt(e.target.value) || 3600)}
              error={errors.accessTokenLifetime?.message}
              disabled={isLoading}
              description={t("clients.form.tokens.accessLifetimeCurrent", { hours: String(accessTokenLifetime / 3600) })}
            />

            <FormInputField
              label={t("clients.form.tokens.refreshLifetime")}
              type="number"
              min={3600}
              value={refreshTokenLifetime}
              onChange={(e) => set("refreshTokenLifetime", parseInt(e.target.value) || 604800)}
              error={errors.refreshTokenLifetime?.message}
              disabled={isLoading}
              description={t("clients.form.tokens.refreshLifetimeCurrent", { days: String(refreshTokenLifetime / 86400) })}
            />
          </div>

          <FormSwitchSubContainer
            id="refreshTokenRotation"
            label={t("clients.form.tokens.rotation")}
            description={t("clients.form.tokens.rotationDescription")}
            checked={refreshTokenRotation}
            onCheckedChange={(checked) => set("refreshTokenRotation", checked)}
            disabled={isLoading}
          />

          <FormSwitchSubContainer
            id="multiResourceRefreshToken"
            label={t("clients.form.tokens.mrrt")}
            description={t("clients.form.tokens.mrrtDescription")}
            checked={multiResourceRefreshToken}
            onCheckedChange={(checked) => set("multiResourceRefreshToken", checked)}
            disabled={isLoading}
          />
        </CardContent>
      </Card>

      {/* Client Keys — required for private_key_jwt, which verifies the client
          assertion against these keys. */}
      {showClientKeysCard && (
        <Card>
          <CardHeader>
            <CardTitle className="text-base">{t("clients.form.keys.title")}</CardTitle>
            <p className="text-sm text-muted-foreground">
              <Trans i18nKey="clients.form.keys.description" components={{ strong: <strong /> }} />
            </p>
          </CardHeader>
          <CardContent className="space-y-6">
            <FormUrlField
              label={t("clients.form.keys.jwksUrl")}
              placeholder={t("clients.form.keys.jwksUrlPlaceholder")}
              description={t("clients.form.keys.jwksUrlDescription")}
              value={jwksUri}
              onChange={(e) => set("jwksUri", e.target.value)}
              error={errors.jwksUri?.message}
              disabled={isLoading || !!jwks.trim()}
            />

            <FormTextareaField
              label={t("clients.form.keys.inlineJwks")}
              rows={8}
              className="font-mono text-xs"
              placeholder={JWKS_PLACEHOLDER}
              description={t("clients.form.keys.inlineJwksDescription")}
              value={jwks}
              onChange={(e) => set("jwks", e.target.value)}
              error={errors.jwks?.message}
              disabled={isLoading || !!jwksUri.trim()}
            />
          </CardContent>
        </Card>
      )}

      {/* Service identity — only an m2m client can act as a service principal. */}
      {clientType === "m2m" && (
        <Card>
          <CardHeader>
            <CardTitle className="text-base">{t("clients.form.serviceIdentity.title")}</CardTitle>
            <p className="text-sm text-muted-foreground">
              {t("clients.form.serviceIdentity.description")}
            </p>
          </CardHeader>
          <CardContent>
            <FormSelectField
              label={t("clients.form.serviceIdentity.label")}
              placeholder={t("clients.form.serviceIdentity.none")}
              options={serviceOptions}
              value={serviceId}
              onValueChange={(value) => set("serviceId", value)}
              disabled={isSystemClient || isLoading}
              description={t("clients.form.serviceIdentity.fieldDescription")}
            />
          </CardContent>
        </Card>
      )}

      {/* Token binding & logout endpoints — first-class client settings, not
          config keys. */}
      <Card>
        <CardHeader>
          <CardTitle className="text-base">{t("clients.form.logout.title")}</CardTitle>
          <p className="text-sm text-muted-foreground">
            {t("clients.form.logout.description")}
          </p>
        </CardHeader>
        <CardContent className="space-y-6">
          <FormSwitchSubContainer
            id="dpop-required"
            label={t("clients.form.logout.dpop")}
            description={t("clients.form.logout.dpopDescription")}
            checked={dpopRequired}
            onCheckedChange={(checked) => set("dpopRequired", checked)}
            disabled={isSystemClient || isLoading}
          />

          <FormUrlField
            label={t("clients.form.logout.backchannel")}
            placeholder={t("clients.form.logout.backchannelPlaceholder")}
            description={t("clients.form.logout.backchannelDescription")}
            value={backchannelLogoutUri}
            onChange={(e) => set("backchannelLogoutUri", e.target.value)}
            disabled={isLoading}
          />

          <FormSwitchSubContainer
            id="backchannel-logout-session-required"
            label={t("clients.form.logout.sessionRequired")}
            description={t("clients.form.logout.sessionRequiredDescription")}
            checked={backchannelLogoutSessionRequired}
            onCheckedChange={(checked) => set("backchannelLogoutSessionRequired", checked)}
            error={errors.backchannelLogoutSessionRequired?.message}
            disabled={isLoading || !backchannelLogoutUri.trim()}
          />

          <FormUrlField
            label={t("clients.form.logout.frontchannel")}
            placeholder={t("clients.form.logout.frontchannelPlaceholder")}
            description={t("clients.form.logout.frontchannelDescription")}
            value={frontchannelLogoutUri}
            onChange={(e) => set("frontchannelLogoutUri", e.target.value)}
            disabled={isLoading}
          />
        </CardContent>
      </Card>

      {/* Step-up & Session Security */}
      <Card>
        <CardHeader>
          <CardTitle className="text-base">{t("clients.configSections.stepUpSession.title")}</CardTitle>
          <p className="text-sm text-muted-foreground">
            {t("clients.form.stepUp.description")}
          </p>
        </CardHeader>
        <CardContent className="space-y-6">
          <FormSelectField
            label={t("clients.form.stepUp.acr")}
            placeholder={t("clients.form.inheritTenantDefault")}
            options={requiredAcrOptions}
            value={requiredAcr}
            onValueChange={(value) => set("requiredAcr", value)}
            disabled={isSystemClient || isLoading}
            description={t("clients.form.stepUp.acrDescription")}
          />

          <FormSelectField
            label={t("clients.form.stepUp.idTokenAlg")}
            placeholder={t("clients.form.inheritTenantDefault")}
            options={idTokenAlgOptions}
            value={idTokenAlg}
            onValueChange={(value) => set("idTokenAlg", value)}
            disabled={isSystemClient || isLoading}
            description={t("clients.form.stepUp.idTokenAlgDescription")}
          />

          <div className="grid gap-4 md:grid-cols-2">
            <FormInputField
              label={t("clients.form.stepUp.idleTimeout")}
              type="number"
              min={1}
              value={sessionIdleTimeout}
              onChange={(e) => set("sessionIdleTimeout", e.target.value)}
              error={errors.sessionIdleTimeout?.message}
              placeholder={t("clients.form.inheritTenantDefault")}
              disabled={isSystemClient || isLoading}
              description={t("clients.form.stepUp.idleTimeoutDescription")}
            />

            <FormInputField
              label={t("clients.form.stepUp.absoluteTimeout")}
              type="number"
              min={1}
              value={sessionAbsoluteTimeout}
              onChange={(e) => set("sessionAbsoluteTimeout", e.target.value)}
              error={errors.sessionAbsoluteTimeout?.message}
              placeholder={t("clients.form.inheritTenantDefault")}
              disabled={isSystemClient || isLoading}
              description={t("clients.form.stepUp.absoluteTimeoutDescription")}
            />
          </div>
        </CardContent>
      </Card>
    </>
  )
}
