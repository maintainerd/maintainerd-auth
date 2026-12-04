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
import type { ClientType } from "@/services/api/clients/types"
import type { ClientTypeCapability } from "./clientTypeConfig"
import { ID_TOKEN_ALG_INHERIT, REQUIRED_ACR_INHERIT, type ClientFormState } from "./useClientFormState"

const ID_TOKEN_ALG_OPTIONS: SelectOption[] = [
  { value: ID_TOKEN_ALG_INHERIT, label: "Inherit tenant default" },
  { value: "RS256", label: "RS256" },
  { value: "PS256", label: "PS256" },
]

const REQUIRED_ACR_OPTIONS: SelectOption[] = [
  { value: REQUIRED_ACR_INHERIT, label: "Inherit tenant default" },
  { value: "1", label: "Password / single factor (ACR 1)" },
  { value: "2", label: "Require step-up — MFA (ACR 2)" },
]

/** OAuth flow, tokens, keys, service identity, logout and step-up cards of the client form (UIX-016). */
export function ClientOAuthSections({
  state,
  capability,
  clientType,
  isLoading,
  isSystemClient,
}: {
  state: ClientFormState
  capability: ClientTypeCapability
  clientType: ClientType
  isLoading: boolean
  isSystemClient: boolean
}) {
  const {
    grantTypes,
    setGrantTypes,
    responseTypes,
    setResponseTypes,
    tokenEndpointAuthMethod,
    setTokenEndpointAuthMethod,
    allowedScopes,
    setAllowedScopes,
    requireConsent,
    setRequireConsent,
    pkceRequired,
    setPkceRequired,
    accessTokenLifetime,
    setAccessTokenLifetime,
    refreshTokenLifetime,
    setRefreshTokenLifetime,
    allowRegistration,
    setAllowRegistration,
    allowMagicLink,
    setAllowMagicLink,
    brandingId,
    setBrandingId,
    brandingOptions,
    refreshTokenRotation,
    setRefreshTokenRotation,
    multiResourceRefreshToken,
    setMultiResourceRefreshToken,
    serviceId,
    setServiceId,
    serviceOptions,
    dpopRequired,
    setDpopRequired,
    backchannelLogoutUri,
    setBackchannelLogoutUri,
    frontchannelLogoutUri,
    setFrontchannelLogoutUri,
    backchannelLogoutSessionRequired,
    setBackchannelLogoutSessionRequired,
    jwks,
    setJwks,
    jwksUri,
    setJwksUri,
    requiredAcr,
    setRequiredAcr,
    idTokenAlg,
    setIdTokenAlg,
    sessionIdleTimeout,
    setSessionIdleTimeout,
    sessionAbsoluteTimeout,
    setSessionAbsoluteTimeout,
    markDirty,
    toggleConfigValue,
  } = state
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
          <CardTitle className="text-base">OAuth Flow Configuration</CardTitle>
          <p className="text-sm text-muted-foreground">
            Configure the standard OAuth and OIDC behavior for this client.
          </p>
        </CardHeader>
        <CardContent className="space-y-6">
          <div className="space-y-3">
            <div>
              <Label>Grant Types</Label>
              <p className="text-xs text-muted-foreground">
                Select the OAuth grant types this client can use.
              </p>
            </div>
            <div className="grid gap-3 md:grid-cols-3">
              {capability.grantTypeOptions.map((option) => (
                <FormCheckboxField
                  key={option.value}
                  id={`grant-${option.value}`}
                  label={option.label}
                  checked={grantTypes.includes(option.value)}
                  onCheckedChange={() => toggleConfigValue(option.value, grantTypes, setGrantTypes)}
                  disabled={isSystemClient || isLoading}
                />
              ))}
            </div>
          </div>

          {capability.showResponseTypes && (
            <div className="space-y-3">
              <div>
                <Label>Response Types</Label>
                <p className="text-xs text-muted-foreground">
                  Select the authorization response types this client supports.
                </p>
              </div>
              <div className="grid gap-3 md:grid-cols-3">
                <FormCheckboxField
                  id="response-code"
                  label="Code"
                  checked={responseTypes.includes("code")}
                  onCheckedChange={() => toggleConfigValue("code", responseTypes, setResponseTypes)}
                  disabled={isSystemClient || isLoading}
                />
              </div>
            </div>
          )}

          <FormSelectField
            label="Token Endpoint Auth Method"
            placeholder="Select auth method"
            options={capability.authMethodOptions}
            value={tokenEndpointAuthMethod}
            onValueChange={(value) => { markDirty(); setTokenEndpointAuthMethod(value) }}
            disabled={isSystemClient || isLoading || capability.isPublic}
            description={capability.isPublic
              ? "Public clients do not authenticate with a secret at the token endpoint"
              : "How this client authenticates when calling the token endpoint"}
            required
          />

          <FormScopeField
            label="Allowed Scopes"
            placeholder="openid, profile, email"
            value={allowedScopes}
            onValueChange={(value) => { markDirty(); setAllowedScopes(value) }}
            disabled={isSystemClient || isLoading}
            description="Comma-separated scopes this client can request. Use Browse to pick common scopes."
          />

          <div className="grid gap-4 md:grid-cols-2">
            <FormSwitchSubContainer
              id="requireConsent"
              label="Require Consent"
              description="Require user consent before issuing tokens for this client"
              checked={requireConsent}
              onCheckedChange={(checked) => { markDirty(); setRequireConsent(checked) }}
              disabled={isSystemClient || isLoading}
            />

            <div data-md-listing-nested className="rounded-md border p-4">
              <FormSelectField
                label="Branding template"
                placeholder="Select branding"
                options={brandingOptions}
                value={brandingId}
                onValueChange={(value) => { markDirty(); setBrandingId(value) }}
                disabled={isLoading}
                description="Optional — the branding applied to this client's login and registration pages. Defaults to the tenant's active branding."
              />
            </div>

            <FormSwitchSubContainer
              id="allow-registration"
              label="Allow registration"
              description="Allow self-service registration for this client. Does not affect login for existing users or invite acceptance."
              checked={allowRegistration}
              onCheckedChange={(checked) => { markDirty(); setAllowRegistration(checked) }}
              disabled={isLoading}
            />

            <FormSwitchSubContainer
              id="allow-magic-link"
              label="Allow magic-link sign-in"
              description="Offer passwordless sign-in by emailed link on this client's login page. Possession of the inbox becomes sufficient to authenticate, so this is off unless you enable it."
              checked={allowMagicLink}
              onCheckedChange={(checked) => { markDirty(); setAllowMagicLink(checked) }}
              disabled={isLoading}
            />

            {capability.pkce !== "none" && (
              <FormSwitchSubContainer
                id="pkceRequired"
                label="Require PKCE"
                description={pkceForced
                  ? "Required for this client type and cannot be disabled"
                  : "Require proof key verification for authorization code flows"}
                checked={pkceForced ? true : pkceRequired}
                onCheckedChange={(checked) => { markDirty(); setPkceRequired(checked) }}
                disabled={pkceForced || isSystemClient || isLoading}
              />
            )}
          </div>
        </CardContent>
      </Card>

      {/* Token Configuration */}
      <Card>
        <CardHeader>
          <CardTitle className="text-base">Token Configuration</CardTitle>
          <p className="text-sm text-muted-foreground">
            Configure token lifetimes and security settings.
          </p>
        </CardHeader>
        <CardContent className="space-y-6">
          <div className="grid gap-4 md:grid-cols-2">
            <FormInputField
              label="Access Token Lifetime (seconds)"
              type="number"
              min={300}
              max={86400}
              value={accessTokenLifetime}
              onChange={(e) => { markDirty(); setAccessTokenLifetime(parseInt(e.target.value) || 3600) }}
              disabled={isLoading}
              description={`Current: ${accessTokenLifetime / 3600} hours (300-86400 seconds)`}
            />

            <FormInputField
              label="Refresh Token Lifetime (seconds)"
              type="number"
              min={3600}
              value={refreshTokenLifetime}
              onChange={(e) => { markDirty(); setRefreshTokenLifetime(parseInt(e.target.value) || 604800) }}
              disabled={isLoading}
              description={`Current: ${refreshTokenLifetime / 86400} days`}
            />
          </div>

          <FormSwitchSubContainer
            id="refreshTokenRotation"
            label="Refresh Token Rotation"
            description="Issue a new refresh token with each access token refresh"
            checked={refreshTokenRotation}
            onCheckedChange={(checked) => { markDirty(); setRefreshTokenRotation(checked) }}
            disabled={isLoading}
          />

          <FormSwitchSubContainer
            id="multiResourceRefreshToken"
            label="Multi-Resource Refresh Token (MRRT)"
            description="Allow one refresh token to receive access tokens for multiple APIs"
            checked={multiResourceRefreshToken}
            onCheckedChange={(checked) => { markDirty(); setMultiResourceRefreshToken(checked) }}
            disabled={isLoading}
          />
        </CardContent>
      </Card>

      {/* Client Keys — required for private_key_jwt, which verifies the client
          assertion against these keys. */}
      {showClientKeysCard && (
        <Card>
          <CardHeader>
            <CardTitle className="text-base">Client Keys</CardTitle>
            <p className="text-sm text-muted-foreground">
              The client&apos;s <strong>public</strong> keys, used to verify the signed client
              assertion. Provide either a JWKS URL or an inline JWK Set — not both.
            </p>
          </CardHeader>
          <CardContent className="space-y-6">
            <FormUrlField
              label="JWKS URL"
              placeholder="https://your-app.com/.well-known/jwks.json"
              description="Fetched over https when a client assertion is verified. Preferred, because rotating a key needs no change here."
              value={jwksUri}
              onChange={(e) => { markDirty(); setJwksUri(e.target.value) }}
              disabled={isLoading || !!jwks.trim()}
            />

            <FormTextareaField
              label="Inline JWK Set"
              rows={8}
              className="font-mono text-xs"
              placeholder={'{\n  "keys": [\n    { "kty": "RSA", "kid": "...", "n": "...", "e": "AQAB" }\n  ]\n}'}
              description="Paste the public JWK Set. Never paste a private key — the server rejects any JWK containing a private component."
              value={jwks}
              onChange={(e) => { markDirty(); setJwks(e.target.value) }}
              disabled={isLoading || !!jwksUri.trim()}
            />
          </CardContent>
        </Card>
      )}

      {/* Service identity — only an m2m client can act as a service principal. */}
      {clientType === "m2m" && (
        <Card>
          <CardHeader>
            <CardTitle className="text-base">Service Identity</CardTitle>
            <p className="text-sm text-muted-foreground">
              Bind this client to a service to make it that service&apos;s credential.
              Tokens it receives then carry the service as their principal, and the
              policies attached to that service decide what it may call.
            </p>
          </CardHeader>
          <CardContent>
            <FormSelectField
              label="Acts as service"
              placeholder="Not a service credential"
              options={serviceOptions}
              value={serviceId}
              onValueChange={(value) => { markDirty(); setServiceId(value) }}
              disabled={isSystemClient || isLoading}
              description="Only machine-to-machine clients can act as a service: a public client cannot keep a credential."
            />
          </CardContent>
        </Card>
      )}

      {/* Token binding & logout endpoints — first-class client settings, not
          config keys. */}
      <Card>
        <CardHeader>
          <CardTitle className="text-base">Token Binding &amp; Logout</CardTitle>
          <p className="text-sm text-muted-foreground">
            Sender-constrained tokens and the OIDC logout endpoints this client exposes.
          </p>
        </CardHeader>
        <CardContent className="space-y-6">
          <FormSwitchSubContainer
            id="dpop-required"
            label="Require DPoP (sender-constrained tokens)"
            description="Binds this client's tokens to a key it holds, so a stolen token is useless without the private key. The client must send a DPoP proof on every token and API request."
            checked={dpopRequired}
            onCheckedChange={(checked) => { markDirty(); setDpopRequired(checked) }}
            disabled={isSystemClient || isLoading}
          />

          <FormUrlField
            label="Back-channel Logout URI"
            placeholder="https://your-app.com/logout/backchannel"
            description="Server-to-server endpoint notified when the user's session ends. Called without a browser, so it must be reachable from this server."
            value={backchannelLogoutUri}
            onChange={(e) => { markDirty(); setBackchannelLogoutUri(e.target.value) }}
            disabled={isLoading}
          />

          <FormSwitchSubContainer
            id="backchannel-logout-session-required"
            label="Include the session ID in back-channel logout"
            description="Sends the sid claim in the logout token so the client can end one session instead of all of the user's sessions."
            checked={backchannelLogoutSessionRequired}
            onCheckedChange={(checked) => { markDirty(); setBackchannelLogoutSessionRequired(checked) }}
            disabled={isLoading || !backchannelLogoutUri.trim()}
          />

          <FormUrlField
            label="Front-channel Logout URI"
            placeholder="https://your-app.com/logout/frontchannel"
            description="Loaded in a hidden iframe during logout so the client can clear its own browser session."
            value={frontchannelLogoutUri}
            onChange={(e) => { markDirty(); setFrontchannelLogoutUri(e.target.value) }}
            disabled={isLoading}
          />
        </CardContent>
      </Card>

      {/* Step-up & Session Security */}
      <Card>
        <CardHeader>
          <CardTitle className="text-base">Step-up &amp; Session Security</CardTitle>
          <p className="text-sm text-muted-foreground">
            Per-client overrides for authentication assurance and session lifetimes.
            Leave blank to inherit the tenant security policy.
          </p>
        </CardHeader>
        <CardContent className="space-y-6">
          <FormSelectField
            label="Required Authentication Level (ACR)"
            placeholder="Inherit tenant default"
            options={REQUIRED_ACR_OPTIONS}
            value={requiredAcr}
            onValueChange={(value) => { markDirty(); setRequiredAcr(value) }}
            disabled={isSystemClient || isLoading}
            description="Minimum assurance required to access this client. Step-up forces MFA at sign-in even when the tenant default does not."
          />

          <FormSelectField
            label="ID Token Signature Algorithm"
            placeholder="Inherit tenant default"
            options={ID_TOKEN_ALG_OPTIONS}
            value={idTokenAlg}
            onValueChange={(value) => { markDirty(); setIdTokenAlg(value) }}
            disabled={isSystemClient || isLoading}
            description="Algorithm for this application's ID tokens (id_token_signed_response_alg). Pick PS256 only if the application's OIDC library accepts it."
          />

          <div className="grid gap-4 md:grid-cols-2">
            <FormInputField
              label="Session Idle Timeout (seconds)"
              type="number"
              min={1}
              value={sessionIdleTimeout}
              onChange={(e) => { markDirty(); setSessionIdleTimeout(e.target.value) }}
              placeholder="Inherit tenant default"
              disabled={isSystemClient || isLoading}
              description="Sliding window of inactivity before the session expires."
            />

            <FormInputField
              label="Session Absolute Timeout (seconds)"
              type="number"
              min={1}
              value={sessionAbsoluteTimeout}
              onChange={(e) => { markDirty(); setSessionAbsoluteTimeout(e.target.value) }}
              placeholder="Inherit tenant default"
              disabled={isSystemClient || isLoading}
              description="Hard cap on total session lifetime regardless of activity."
            />
          </div>
        </CardContent>
      </Card>
    </>
  )
}
