import { useEffect } from "react"
import { useForm, type Resolver } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
import {
  getPrefillIssuer,
  getProviderConnectionSchema,
  getProviderKind,
  isOAuth2OnlyProvider,
  useProviderConfig,
} from "@/components/provider-config"
import { identityProviderSchema, type IdentityProviderFormData } from "@/lib/validations"
import type { IdentityProviderDetail as IdentityProvider, IdentityProviderStatus, ProviderOption } from "@/services/api/identity-providers/types"

const CREATE_DEFAULTS: IdentityProviderFormData = {
  name: "",
  displayName: "",
  provider: "maintainerd",
  status: "active",
  issuer: "",
  clientId: "",
  clientSecret: "",
  // New providers default JIT ON: a fresh external connection auto-provisions
  // accounts on first login unless the admin unchecks it. (Edit mode below
  // always shows the provider's stored value, never this default.)
  allowJITProvisioning: true,
  allowRegistration: true,
  allowTokenFederation: false,
  allowTokenExchange: false,
  allowedAudiences: "",
  emailDomains: "",
}

// Tokenizer for list fields submitted to the backend (email domains, allowed
// audiences). Splits on whitespace, comma, or newline — kept identical to the
// yup emailDomains tokenizer and useProviderConfig's parseList so a value that
// validates is split into exactly the same tokens on submit (space-separated
// domains no longer collapse into one invalid token the backend rejects).
function parseList(value: string | null | undefined): string[] {
  return (value ?? "")
    .split(/[\s,\n]+/)
    .map((item) => item.trim())
    .filter(Boolean)
}

function formatList(values: string[] | null | undefined): string {
  return (values ?? []).join(", ")
}

/** The form values of a stored provider. Its secret never comes back. */
function valuesFromProvider(provider: IdentityProvider): IdentityProviderFormData {
  return {
    name: provider.name,
    displayName: provider.display_name,
    provider: provider.provider,
    status: provider.status as "active" | "inactive",
    issuer: provider.issuer ?? "",
    clientId: provider.provider_client_id ?? "",
    clientSecret: "",
    allowJITProvisioning: provider.allow_jit_provisioning ?? false,
    allowRegistration: provider.allow_registration ?? true,
    allowTokenFederation: provider.allow_token_federation ?? false,
    allowTokenExchange: provider.allow_token_exchange ?? false,
    allowedAudiences: formatList(provider.allowed_audiences),
    emailDomains: formatList(provider.email_domains),
  }
}

/**
 * The identity provider form: its values, the settings that depend on the
 * chosen provider, and the request a save sends. The edit page and the
 * step-by-step form for a new one share it (UIX-389).
 */
export function useProviderForm(stored?: IdentityProvider, initial?: Partial<IdentityProviderFormData>) {
  const form = useForm<IdentityProviderFormData>({
    resolver: yupResolver(identityProviderSchema) as Resolver<IdentityProviderFormData>,
    defaultValues: { ...CREATE_DEFAULTS, ...initial },
    mode: "onTouched",
    reValidateMode: "onChange",
  })
  const { reset, setValue, watch } = form

  // Dynamic, provider-aware configuration. Re-renders its fields whenever the
  // selected provider changes; both the well-known and additional fields are
  // merged into a single `config` JSON on save.
  const selectedProvider = watch("provider")
  const connectionSchema = getProviderConnectionSchema(selectedProvider)
  const providerConfig = useProviderConfig(selectedProvider)

  // The built-in provider is the seeded, undeletable system record (is_system).
  // It authenticates locally and has no external OIDC connection/config, so its
  // (read-only) edit view hides the connection + config cards. Every other
  // maintainerd provider is a regular external federation to a different
  // organization's Maintainerd instance and shows the full OIDC connection UI.
  const isBuiltInSystem = stored?.is_system === true
  const showConnection = Boolean(connectionSchema) && !isBuiltInSystem
  // Test Connection probes OIDC discovery (/.well-known/openid-configuration) +
  // JWKS, so it's only meaningful for OIDC providers. OAuth2-only providers
  // (github/facebook/x) publish no discovery document, so the probe can't apply.
  const canTestConnection = showConnection && !isOAuth2OnlyProvider(selectedProvider)
  // Token federation accepts foreign OIDC ID tokens from this issuer, so it only
  // makes sense for OIDC providers — the ones that have an issuer. OAuth2-only
  // providers (github/facebook/x) issue no OIDC ID token and expose no issuer,
  // and SAML/system have no OIDC connection, so the toggle is hidden for them.
  // (Left visible it would demand an issuer the form correctly hides → an
  // unfillable "issuer required" error.)
  const supportsTokenFederation = showConnection && !isOAuth2OnlyProvider(selectedProvider)

  // Load the stored provider.
  useEffect(() => {
    if (!stored) return
    reset(valuesFromProvider(stored))
    providerConfig.load(stored.config, stored.provider)
    // providerConfig.load is stable; intentionally keyed to the fetched record
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [stored, reset])

  // A chosen provider brings its well-known Issuer URL (e.g. https://gitlab.com),
  // so nobody retypes a fixed value; one with an address per install starts
  // empty. Going back to the stored provider brings its saved issuer back. An
  // issuer of the provider before must not stay: GitHub has no issuer field, so
  // it would block the save with an error that nobody can see (UIX-389).
  useEffect(() => {
    setValue("issuer", stored && stored.provider === selectedProvider ? (stored.issuer ?? "") : getPrefillIssuer(selectedProvider))
  }, [selectedProvider, stored, setValue])

  // Token federation is invalid for providers with no OIDC issuer. Force it off
  // whenever it isn't supported so a stale `true` (e.g. left over from switching
  // away from an OIDC provider) can't require an issuer the form hides — the
  // "issuer required" trap on OAuth2-only providers.
  useEffect(() => {
    if (!supportsTokenFederation) {
      setValue("allowTokenFederation", false)
      setValue("allowTokenExchange", false)
    }
  }, [supportsTokenFederation, setValue])

  /** What the server stores. The secret is only sent when one was typed. */
  const buildRequest = (formData: IdentityProviderFormData) => {
    // The built-in system record keeps its system type; every other provider
    // derives its type from the selected provider (maintainerd → enterprise).
    const config = isBuiltInSystem ? {} : providerConfig.buildConfig()
    const providerType = isBuiltInSystem ? "system" : getProviderKind(formData.provider)
    const clientSecret = (formData.clientSecret ?? "").trim()
    return {
      name: formData.name,
      display_name: formData.displayName,
      provider: formData.provider as ProviderOption,
      provider_type: providerType,
      issuer: showConnection ? (formData.issuer ?? "").trim() || null : null,
      provider_client_id: showConnection ? (formData.clientId ?? "").trim() || null : null,
      allow_jit_provisioning: showConnection ? Boolean(formData.allowJITProvisioning) : false,
      allow_registration: Boolean(formData.allowRegistration),
      allow_token_federation: Boolean(formData.allowTokenFederation),
      allow_token_exchange: Boolean(formData.allowTokenExchange),
      allowed_audiences: parseList(formData.allowedAudiences),
      email_domains: showConnection ? parseList(formData.emailDomains) : [],
      config,
      status: formData.status as IdentityProviderStatus,
      ...(clientSecret ? { provider_client_secret: clientSecret } : {}),
    }
  }

  return { form, providerConfig, selectedProvider, connectionSchema, showConnection, canTestConnection, supportsTokenFederation, isBuiltInSystem, buildRequest }
}

/**
 * What the connection test asks for. Field names match the backend
 * TestConnectionRequestDTO; the probe derives the discovery document from
 * discovery_url (= the OIDC issuer).
 */
export function connectionTestRequest(formData: IdentityProviderFormData): Record<string, unknown> {
  const clientSecret = (formData.clientSecret ?? "").trim()
  return {
    provider: formData.provider,
    discovery_url: (formData.issuer ?? "").trim(),
    client_id: (formData.clientId ?? "").trim(),
    ...(clientSecret ? { client_secret: clientSecret } : {}),
  }
}

// Backend snake_case field keys → form field names.
export const BACKEND_FIELD_MAP: Record<string, keyof IdentityProviderFormData> = {
  name: "name",
  display_name: "displayName",
  provider: "provider",
  provider_type: "provider",
  status: "status",
  issuer: "issuer",
  provider_client_id: "clientId",
  provider_client_secret: "clientSecret",
  allowed_audiences: "allowedAudiences",
  email_domains: "emailDomains",
}

// The only 409 the server words by field: "another identity provider already
// uses this issuer". Any other conflict is the provider's name.
export const ISSUER_CONFLICT_HINTS = [["issuer", "issuer"]] as const
