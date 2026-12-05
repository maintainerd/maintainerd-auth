import { useEffect, useRef, useState } from "react"
import { useTranslation } from "react-i18next"
import type { SelectOption } from "@/components/form"
import { useBrandings } from "@/hooks/useBranding"
import { useServices } from "@/hooks/useServices"
import { useMetadataFields } from "@/hooks/useMetadataFields"
import type { ClientConfig, ClientCredentialsResponse, ClientResponse, ClientType } from "@/services/api/clients/types"
import {
  COMMON_CLIENT_CONFIG_KEYS,
  getClientMetadata,
  getPassthroughClientConfig,
  parseBooleanConfigValue,
  parseNumberConfigValue,
  parseStringArrayConfigValue,
  parseStringConfigValue,
} from "../clientConfig"
import { getClientTypeCapability, type ClientTypeCapability } from "./clientTypeConfig"
import type { UriEntry } from "./UriListField"

export const NO_SERVICE = "__none__"
export const NO_BRANDING = "__none__"

// Required authentication level (ACR) override. "inherit" is the sentinel for
// "no override" — the client follows the tenant security policy. It maps to an
// absent required_acr in the persisted config.
export const REQUIRED_ACR_INHERIT = "inherit"
// ID token signing algorithm override (OIDC Registration
// id_token_signed_response_alg). "inherit" = the tenant token signing algorithm.
export const ID_TOKEN_ALG_INHERIT = "inherit"

// Client metadata allows provider-style snake_case keys, must not shadow the
// standard config controls, and follows the shared metadata-editor rules.
const METADATA_OPTIONS = {
  reservedKeys: COMMON_CLIENT_CONFIG_KEYS,
  allowUnderscore: true,
  maxKeyLength: 50,
} as const

/**
 * The client form's state that lives outside react-hook-form: OAuth and token
 * config, URI lists, keys, logout, security overrides and metadata, with the
 * hydration from an existing client (split out of ClientAddOrUpdateForm, UIX-016).
 */
export function useClientFormState({
  isEditing,
  clientData,
  clientConfigData,
  clientType,
}: {
  isEditing: boolean
  clientData: ClientResponse | undefined
  clientConfigData: ClientConfig | undefined
  clientType: ClientType
}) {
  const { t } = useTranslation()
  // Application URIs state (with IDs for tracking existing URIs)
  const [redirectUris, setRedirectUris] = useState<UriEntry[]>([{ uri: "" }])
  // The one-time plaintext credentials from creation. Held so the operator can copy
  // them before leaving; the secret is unrecoverable afterwards.
  const [issuedSecret, setIssuedSecret] = useState<ClientCredentialsResponse | null>(null)
  // Set when the client was created but its URIs were not saved, so the
  // credentials panel can say so instead of losing the secret to an error.
  const [uriSaveError, setUriSaveError] = useState<string | null>(null)
  const [allowedLogoutUrls, setAllowedLogoutUrls] = useState<UriEntry[]>([{ uri: "" }])

  // Extra web origins (with IDs for tracking existing URIs)
  const [corsAllowedOrigins, setCorsAllowedOrigins] = useState<UriEntry[]>([{ uri: "" }])

  // OAuth and token configuration state
  const [grantTypes, setGrantTypes] = useState<string[]>(["authorization_code", "refresh_token"])
  const [responseTypes, setResponseTypes] = useState<string[]>(["code"])
  const [tokenEndpointAuthMethod, setTokenEndpointAuthMethod] = useState<string>("none")
  const [allowedScopes, setAllowedScopes] = useState<string>("")
  const [requireConsent, setRequireConsent] = useState<boolean>(true)
  const [pkceRequired, setPkceRequired] = useState<boolean>(true)
  const [accessTokenLifetime, setAccessTokenLifetime] = useState<number>(3600)
  const [refreshTokenLifetime, setRefreshTokenLifetime] = useState<number>(604800)
  const [allowRegistration, setAllowRegistration] = useState<boolean>(true)
  // Passwordless email sign-in is opt-in: default off for a new client.
  const [allowMagicLink, setAllowMagicLink] = useState<boolean>(false)
  const [brandingId, setBrandingId] = useState<string>(NO_BRANDING)
  const { data: brandings } = useBrandings()
  const brandingOptions: SelectOption[] = [
    { value: NO_BRANDING, label: t("clients.form.brandingDefault") },
    ...(brandings ?? []).map((b) => ({
      value: b.branding_id,
      label: b.is_active ? t("clients.form.brandingActive", { name: b.name }) : b.name,
    })),
  ]
  const [refreshTokenRotation, setRefreshTokenRotation] = useState<boolean>(false)
  const [multiResourceRefreshToken, setMultiResourceRefreshToken] = useState<boolean>(false)

  // Sender-constrained tokens (RFC 9449) and the OIDC logout endpoints. These are
  // first-class client columns, not config keys, so they travel on the request body.
  // The service this client authenticates AS. Only meaningful for m2m: binding is
  // what makes the token carry `svc`, the principal the policy bundle resolves.
  const [serviceId, setServiceId] = useState<string>(NO_SERVICE)
  const { data: servicesData } = useServices({ page: 1, limit: 100 })
  const serviceOptions: SelectOption[] = [
    { value: NO_SERVICE, label: t("clients.form.serviceIdentity.none") },
    ...(servicesData?.rows ?? []).map((service: { service_id: string; name: string; display_name?: string }) => ({
      value: service.service_id,
      label: service.display_name || service.name,
    })),
  ]

  const [dpopRequired, setDpopRequired] = useState<boolean>(false)
  const [backchannelLogoutUri, setBackchannelLogoutUri] = useState<string>("")
  const [frontchannelLogoutUri, setFrontchannelLogoutUri] = useState<string>("")
  const [backchannelLogoutSessionRequired, setBackchannelLogoutSessionRequired] = useState<boolean>(false)

  // The client's public keys, used by private_key_jwt to verify client assertions.
  // Exactly one of the two is stored (RFC 7591 §2).
  const [jwks, setJwks] = useState<string>("")
  const [jwksUri, setJwksUri] = useState<string>("")

  // Config keys this form does not edit (mTLS thumbprint, claim mappings, legacy
  // lists) are carried through verbatim on save. The blob is replaced wholesale and
  // the server now clears any mirrored column whose key is absent, so dropping them
  // here would silently revoke settings the operator never saw.
  const passthroughConfig = useRef<Record<string, unknown>>({})

  // Per-client security overrides. Empty / "inherit" means follow the tenant
  // security policy (persisted as an absent key, resolved server-side).
  const [requiredAcr, setRequiredAcr] = useState<string>(REQUIRED_ACR_INHERIT)
  const [idTokenAlg, setIdTokenAlg] = useState<string>(ID_TOKEN_ALG_INHERIT)
  const [sessionIdleTimeout, setSessionIdleTimeout] = useState<string>("")
  const [sessionAbsoluteTimeout, setSessionAbsoluteTimeout] = useState<string>("")

  // Most of this form lives outside React Hook Form (OAuth toggles, URI lists,
  // metadata, …), so RHF's isDirty alone under-reports unsaved changes. Every
  // user-facing handler below marks local dirtiness; hydration effects use the
  // raw setters so loading a client never counts as an edit.
  const [isLocalDirty, setIsLocalDirty] = useState(false)
  const markDirty = () => setIsLocalDirty(true)


  // Custom metadata via shared hook (client rules: snake_case keys allowed,
  // standard config keys reserved).
  const {
    customFields,
    metadataError,
    addCustomField,
    removeCustomField,
    updateCustomField,
    buildPayload,
    resetFields,
  } = useMetadataFields({ ...METADATA_OPTIONS, reservedKeysMessage: t("clients.form.metadata.reservedKeys") })

  // When the operator switches client type, apply that type's OAuth defaults.
  // Guarded so it never clobbers values hydrated from an existing client (edit
  // mode seeds prevTypeRef with the loaded type below).
  const prevTypeRef = useRef<ClientType>(clientType)
  useEffect(() => {
    if (prevTypeRef.current === clientType) return
    prevTypeRef.current = clientType

    const cap = getClientTypeCapability(clientType)
    setGrantTypes(cap.defaultGrantTypes)
    setResponseTypes(cap.defaultResponseTypes)
    setTokenEndpointAuthMethod(cap.defaultAuthMethod)
    setPkceRequired(cap.pkce === "required")
  }, [clientType])

  // Load existing client data if editing
  useEffect(() => {
    if (isEditing && clientData) {
      setAllowRegistration(clientData.allow_registration ?? true)
      setAllowMagicLink(clientData.allow_magic_link ?? false)
      setDpopRequired(clientData.dpop_required ?? false)
      setServiceId(clientData.service_id ?? NO_SERVICE)
      setBackchannelLogoutUri(clientData.backchannel_logout_uri ?? "")
      setFrontchannelLogoutUri(clientData.frontchannel_logout_uri ?? "")
      setBackchannelLogoutSessionRequired(clientData.backchannel_logout_session_required ?? false)
      setBrandingId(clientData.branding_id || NO_BRANDING)
      // Mark the hydrated type as current so the defaults effect doesn't
      // overwrite the loaded OAuth configuration below.
      prevTypeRef.current = clientData.client_type
    }
  }, [isEditing, clientData])

  // Load URIs from client data when editing (URIs are now included in client response)
  useEffect(() => {
    if (isEditing && clientData?.uris) {
      const uris = clientData.uris

      const redirectUrisData = uris.filter(u => u.type === 'redirect_uri')
      if (redirectUrisData.length > 0) {
        setRedirectUris(redirectUrisData.map(u => ({ uri: u.uri, id: u.uri_id })))
      }

      const allowedLogoutUrlsData = uris.filter(u => u.type === 'logout_uri')
      if (allowedLogoutUrlsData.length > 0) {
        setAllowedLogoutUrls(allowedLogoutUrlsData.map(u => ({ uri: u.uri, id: u.uri_id })))
      }

      // Legacy origin_uri ("Allowed Origins") rows are the same thing as
      // cors_origin_uri; listing them here means saving converts them.
      const corsAllowedOriginsData = uris.filter(u => u.type === 'cors_origin_uri' || u.type === 'origin_uri')
      if (corsAllowedOriginsData.length > 0) {
        setCorsAllowedOrigins(corsAllowedOriginsData.map(u => ({ uri: u.uri, id: u.uri_id })))
      }
    }
  }, [isEditing, clientData])

  // Load config fields when editing
  useEffect(() => {
    if (isEditing && clientConfigData) {
      const config = clientConfigData

      setGrantTypes(parseStringArrayConfigValue(config.grant_types, ["authorization_code", "refresh_token"]))
      setResponseTypes(parseStringArrayConfigValue(config.response_types, ["code"]))
      // Fall back to the client type's own default, NOT "none". The column
      // default is client_secret_basic, so a confidential client whose config blob
      // lacks the key would otherwise hydrate as "none" — and saving that
      // downgraded it to a public client with no credential.
      // Derive the fallback from the FETCHED client's type rather than the watched
      // form state: this effect can run before the form reset has applied, so the
      // watched type may still be the create-mode default.
      const fetchedCapability = getClientTypeCapability(clientData?.client_type ?? clientType)
      setTokenEndpointAuthMethod(
        parseStringConfigValue(config.token_endpoint_auth_method, fetchedCapability.defaultAuthMethod)
      )
      setAllowedScopes(parseStringArrayConfigValue(config.allowed_scopes).join(", "))
      setRequireConsent(parseBooleanConfigValue(config.require_consent ?? config.consent_required, true))
      // Default TRUE, matching the DB column default. Falling back to false meant
      // an absent key silently disabled PKCE on save.
      setPkceRequired(
        parseBooleanConfigValue(config.require_pkce ?? config.pkce_required, true)
      )

      if (config.access_token_lifetime) {
        setAccessTokenLifetime(parseNumberConfigValue(config.access_token_lifetime, 3600))
      }
      if (config.refresh_token_lifetime) {
        setRefreshTokenLifetime(parseNumberConfigValue(config.refresh_token_lifetime, 604800))
      }
      if (config.refresh_token_rotation !== undefined) {
        setRefreshTokenRotation(parseBooleanConfigValue(config.refresh_token_rotation))
      }
      if (config.multi_resource_refresh_token !== undefined) {
        setMultiResourceRefreshToken(parseBooleanConfigValue(config.multi_resource_refresh_token))
      }

      // Security overrides — absent keys fall back to the inherit sentinel / blank.
      const loadedAcr = parseStringConfigValue(config.required_acr, "")
      setRequiredAcr(loadedAcr === "1" || loadedAcr === "2" ? loadedAcr : REQUIRED_ACR_INHERIT)
      const loadedAlg = parseStringConfigValue(config.id_token_signed_response_alg, "")
      setIdTokenAlg(loadedAlg === "RS256" || loadedAlg === "PS256" ? loadedAlg : ID_TOKEN_ALG_INHERIT)
      setSessionIdleTimeout(
        config.session_idle_timeout != null ? String(parseNumberConfigValue(config.session_idle_timeout, 0) || "") : ""
      )
      setSessionAbsoluteTimeout(
        config.session_absolute_timeout != null ? String(parseNumberConfigValue(config.session_absolute_timeout, 0) || "") : ""
      )

      // The keys endpoint reports the EFFECTIVE config, so these are the values the
      // runtime is enforcing rather than whatever was last written to the blob.
      setJwks(config.jwks ? JSON.stringify(config.jwks, null, 2) : "")
      setJwksUri(parseStringConfigValue(config.jwks_uri, ""))

      passthroughConfig.current = getPassthroughClientConfig(config)

      resetFields(getClientMetadata(config))
    }
  }, [isEditing, clientConfigData, clientData?.client_type, clientType, resetFields])

  const toggleConfigValue = (
    value: string,
    selectedValues: string[],
    setSelectedValues: (values: string[]) => void
  ) => {
    markDirty()
    if (selectedValues.includes(value)) {
      setSelectedValues(selectedValues.filter((item) => item !== value))
      return
    }
    setSelectedValues([...selectedValues, value])
  }

  // Generic helpers for the repeatable URI lists.
  const makeUriListHandlers = (
    items: UriEntry[],
    setItems: (items: UriEntry[]) => void
  ) => ({
    onAdd: () => {
      markDirty()
      setItems([...items, { uri: "" }])
    },
    onRemove: (index: number) => {
      markDirty()
      setItems(items.filter((_, i) => i !== index))
    },
    onChange: (index: number, value: string) => {
      markDirty()
      setItems(items.map((item, i) => (i === index ? { ...item, uri: value } : item)))
    },
  })

  const redirectUriHandlers = makeUriListHandlers(redirectUris, setRedirectUris)
  const allowedLogoutHandlers = makeUriListHandlers(allowedLogoutUrls, setAllowedLogoutUrls)
  const corsOriginHandlers = makeUriListHandlers(corsAllowedOrigins, setCorsAllowedOrigins)

  // The config blob saved with the client. URIs are managed separately via the
  // client URI API. Seeded with the keys this form does not edit so saving
  // cannot drop them.
  const buildConfig = (
    capability: ClientTypeCapability,
    idleTimeout: number | null,
    absoluteTimeout: number | null,
  ): Record<string, unknown> => {
    const normalizedScopes = allowedScopes
      .split(",")
      .map((scope) => scope.trim())
      .filter(Boolean)

    const config: Record<string, unknown> = { ...passthroughConfig.current }

    config.grant_types = grantTypes
    config.response_types = capability.showResponseTypes ? responseTypes : []
    config.token_endpoint_auth_method = tokenEndpointAuthMethod
    config.require_consent = requireConsent
    config.pkce_required = capability.pkce === "required" ? true : pkceRequired
    // Always sent, including empty: omitting it would leave a previously set
    // allowlist in place, so the last scope could never be removed. An empty list
    // means "every scope", which the matrix refuses for client_credentials.
    config.allowed_scopes = normalizedScopes

    config.access_token_lifetime = accessTokenLifetime
    config.refresh_token_lifetime = refreshTokenLifetime
    config.refresh_token_rotation = refreshTokenRotation
    config.multi_resource_refresh_token = multiResourceRefreshToken

    // Security overrides — only persisted when set; absent = inherit tenant policy.
    if (requiredAcr !== REQUIRED_ACR_INHERIT) {
      config.required_acr = requiredAcr
    }
    if (idTokenAlg !== ID_TOKEN_ALG_INHERIT) {
      config.id_token_signed_response_alg = idTokenAlg
    }
    if (idleTimeout !== null) {
      config.session_idle_timeout = idleTimeout
    }
    if (absoluteTimeout !== null) {
      config.session_absolute_timeout = absoluteTimeout
    }

    // Exactly one key source, matching RFC 7591 §2 and the server's mapping.
    const trimmedJwksUri = jwksUri.trim()
    const trimmedJwks = jwks.trim()
    if (trimmedJwks) {
      config.jwks = JSON.parse(trimmedJwks)
    } else if (trimmedJwksUri) {
      config.jwks_uri = trimmedJwksUri
    }

    const customConfig = buildPayload()
    if (customConfig) {
      config.custom = customConfig
    }
    return config
  }

  return {
    redirectUris,
    setRedirectUris,
    issuedSecret,
    setIssuedSecret,
    uriSaveError,
    setUriSaveError,
    allowedLogoutUrls,
    setAllowedLogoutUrls,
    corsAllowedOrigins,
    setCorsAllowedOrigins,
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
    passthroughConfig,
    requiredAcr,
    setRequiredAcr,
    idTokenAlg,
    setIdTokenAlg,
    sessionIdleTimeout,
    setSessionIdleTimeout,
    sessionAbsoluteTimeout,
    setSessionAbsoluteTimeout,
    isLocalDirty,
    setIsLocalDirty,
    markDirty,
    customFields,
    metadataError,
    addCustomField,
    removeCustomField,
    updateCustomField,
    buildPayload,
    buildConfig,
    resetFields,
    toggleConfigValue,
    redirectUriHandlers,
    allowedLogoutHandlers,
    corsOriginHandlers,
  }
}

export type ClientFormState = ReturnType<typeof useClientFormState>
