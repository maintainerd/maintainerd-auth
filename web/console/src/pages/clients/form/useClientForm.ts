import { useEffect, useRef, useState } from "react"
import { useTranslation } from "react-i18next"
import { useForm, useFormContext, type FieldPath, type FieldPathValue, type Resolver } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
import { useMetadataFields } from "@/hooks/useMetadataFields"
import { clientSchema, optionalSeconds, type ClientFormData } from "@/lib/validations"
import type { ClientConfig, ClientResponse, ClientType } from "@/services/api/clients/types"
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

const DEFAULT_GRANT_TYPES = ["authorization_code", "refresh_token"]
const DEFAULT_ACCESS_TOKEN_LIFETIME = 3600
const DEFAULT_REFRESH_TOKEN_LIFETIME = 604800

/** A new client: an SPA on the authorization-code flow with PKCE. */
const CREATE_DEFAULTS: ClientFormData = {
  name: "",
  displayName: "",
  clientType: "spa",
  domain: "",
  status: "active",
  grantTypes: DEFAULT_GRANT_TYPES,
  responseTypes: ["code"],
  tokenEndpointAuthMethod: "none",
  allowedScopes: "",
  requireConsent: true,
  pkceRequired: true,
  allowRegistration: true,
  // Passwordless email sign-in is opt-in: default off for a new client.
  allowMagicLink: false,
  brandingId: NO_BRANDING,
  accessTokenLifetime: DEFAULT_ACCESS_TOKEN_LIFETIME,
  refreshTokenLifetime: DEFAULT_REFRESH_TOKEN_LIFETIME,
  refreshTokenRotation: false,
  multiResourceRefreshToken: false,
  jwks: "",
  jwksUri: "",
  serviceId: NO_SERVICE,
  dpopRequired: false,
  backchannelLogoutUri: "",
  backchannelLogoutSessionRequired: false,
  frontchannelLogoutUri: "",
  requiredAcr: REQUIRED_ACR_INHERIT,
  idTokenAlg: ID_TOKEN_ALG_INHERIT,
  sessionIdleTimeout: "",
  sessionAbsoluteTimeout: "",
  redirectUris: [{ uri: "" }],
  allowedLogoutUrls: [{ uri: "" }],
  corsAllowedOrigins: [{ uri: "" }],
}

/** The form values held on the client row itself (first-class columns and URIs). */
function valuesFromClient(client: ClientResponse): Partial<ClientFormData> {
  // A type with no rows keeps its one empty input.
  const uris = (...types: string[]) => {
    const list = (client.uris ?? []).filter((u) => types.includes(u.type)).map((u) => ({ uri: u.uri }))
    return list.length > 0 ? list : [{ uri: "" }]
  }
  return {
    name: client.name,
    displayName: client.display_name,
    clientType: client.client_type,
    domain: client.domain ?? "",
    status: client.status,
    allowRegistration: client.allow_registration ?? true,
    allowMagicLink: client.allow_magic_link ?? false,
    dpopRequired: client.dpop_required ?? false,
    serviceId: client.service_id ?? NO_SERVICE,
    backchannelLogoutUri: client.backchannel_logout_uri ?? "",
    frontchannelLogoutUri: client.frontchannel_logout_uri ?? "",
    backchannelLogoutSessionRequired: client.backchannel_logout_session_required ?? false,
    brandingId: client.branding_id || NO_BRANDING,
    redirectUris: uris("redirect_uri"),
    allowedLogoutUrls: uris("logout_uri"),
    // Legacy origin_uri ("Allowed Origins") rows are the same thing as
    // cors_origin_uri; listing them here means saving converts them.
    corsAllowedOrigins: uris("cors_origin_uri", "origin_uri"),
  }
}

/** The form values held in the client's config blob. */
function valuesFromConfig(config: ClientConfig, clientType: ClientType): Partial<ClientFormData> {
  const loadedAcr = parseStringConfigValue(config.required_acr, "")
  const loadedAlg = parseStringConfigValue(config.id_token_signed_response_alg, "")
  const seconds = (value: unknown) =>
    value != null ? String(parseNumberConfigValue(value, 0) || "") : ""
  return {
    grantTypes: parseStringArrayConfigValue(config.grant_types, DEFAULT_GRANT_TYPES),
    responseTypes: parseStringArrayConfigValue(config.response_types, ["code"]),
    // Fall back to the client type's own default, NOT "none". The column default
    // is client_secret_basic, so a confidential client whose config blob lacks the
    // key would otherwise hydrate as "none" — and saving that downgraded it to a
    // public client with no credential.
    tokenEndpointAuthMethod: parseStringConfigValue(
      config.token_endpoint_auth_method,
      getClientTypeCapability(clientType).defaultAuthMethod,
    ),
    allowedScopes: parseStringArrayConfigValue(config.allowed_scopes).join(", "),
    requireConsent: parseBooleanConfigValue(config.require_consent ?? config.consent_required, true),
    // Default TRUE, matching the DB column default. Falling back to false meant
    // an absent key silently disabled PKCE on save.
    pkceRequired: parseBooleanConfigValue(config.require_pkce ?? config.pkce_required, true),
    accessTokenLifetime: config.access_token_lifetime
      ? parseNumberConfigValue(config.access_token_lifetime, DEFAULT_ACCESS_TOKEN_LIFETIME)
      : DEFAULT_ACCESS_TOKEN_LIFETIME,
    refreshTokenLifetime: config.refresh_token_lifetime
      ? parseNumberConfigValue(config.refresh_token_lifetime, DEFAULT_REFRESH_TOKEN_LIFETIME)
      : DEFAULT_REFRESH_TOKEN_LIFETIME,
    refreshTokenRotation: parseBooleanConfigValue(config.refresh_token_rotation),
    multiResourceRefreshToken: parseBooleanConfigValue(config.multi_resource_refresh_token),
    // Security overrides — absent keys fall back to the inherit sentinel / blank.
    requiredAcr: loadedAcr === "1" || loadedAcr === "2" ? loadedAcr : REQUIRED_ACR_INHERIT,
    idTokenAlg: loadedAlg === "RS256" || loadedAlg === "PS256" ? loadedAlg : ID_TOKEN_ALG_INHERIT,
    sessionIdleTimeout: seconds(config.session_idle_timeout),
    sessionAbsoluteTimeout: seconds(config.session_absolute_timeout),
    // The keys endpoint reports the EFFECTIVE config, so these are the values the
    // runtime is enforcing rather than whatever was last written to the blob.
    jwks: config.jwks ? JSON.stringify(config.jwks, null, 2) : "",
    jwksUri: parseStringConfigValue(config.jwks_uri, ""),
  }
}

/**
 * The client form (UIX-016): one react-hook-form instance validated by
 * clientSchema, hydrated from an existing client, plus the shared metadata
 * editor and the config blob the save writes.
 */
export function useClientForm({
  isEditing,
  clientData,
  clientConfigData,
}: {
  isEditing: boolean
  clientData: ClientResponse | undefined
  clientConfigData: ClientConfig | undefined
}) {
  const { t } = useTranslation()
  const form = useForm<ClientFormData>({
    resolver: yupResolver(clientSchema) as Resolver<ClientFormData>,
    defaultValues: CREATE_DEFAULTS,
    mode: "onTouched",
    reValidateMode: "onChange",
  })
  const { reset, setValue } = form

  // Config keys this form does not edit (mTLS thumbprint, claim mappings, legacy
  // lists) are carried through verbatim on save. The blob is replaced wholesale and
  // the server now clears any mirrored column whose key is absent, so dropping them
  // here would silently revoke settings the operator never saw.
  const passthroughConfig = useRef<Record<string, unknown>>({})

  // Custom metadata via the shared editor hook (client rules: snake_case keys
  // allowed, standard config keys reserved). It keeps its own rows, so its edits
  // mark the form dirty here.
  const {
    customFields,
    metadataError,
    addCustomField,
    removeCustomField,
    updateCustomField,
    buildPayload,
    resetFields,
  } = useMetadataFields({ ...METADATA_OPTIONS, reservedKeysMessage: t("clients.form.metadata.reservedKeys") })
  const [isMetadataDirty, setMetadataDirty] = useState(false)

  // The config arrives on its own request; until it does, its fields keep the
  // create defaults. Values the operator already changed are kept.
  useEffect(() => {
    if (!isEditing || !clientData) return
    reset(
      {
        ...CREATE_DEFAULTS,
        ...valuesFromClient(clientData),
        ...(clientConfigData ? valuesFromConfig(clientConfigData, clientData.client_type) : {}),
      },
      { keepDirtyValues: true },
    )
    if (clientConfigData) {
      passthroughConfig.current = getPassthroughClientConfig(clientConfigData)
      resetFields(getClientMetadata(clientConfigData))
    }
  }, [isEditing, clientData, clientConfigData, reset, resetFields])

  /** When the operator switches client type, apply that type's OAuth defaults. */
  const applyClientTypeDefaults = (clientType: ClientType) => {
    const cap = getClientTypeCapability(clientType)
    const options = { shouldDirty: true, shouldValidate: form.formState.isSubmitted }
    setValue("grantTypes", cap.defaultGrantTypes, options)
    setValue("responseTypes", cap.defaultResponseTypes, options)
    setValue("tokenEndpointAuthMethod", cap.defaultAuthMethod, options)
    setValue("pkceRequired", cap.pkce === "required", options)
  }

  // The config blob saved with the client. URIs are managed separately via the
  // client URI API. Seeded with the keys this form does not edit so saving
  // cannot drop them. Throws on unparseable JWKS JSON.
  const buildConfig = (values: ClientFormData, capability: ClientTypeCapability): Record<string, unknown> => {
    const config: Record<string, unknown> = { ...passthroughConfig.current }

    config.grant_types = values.grantTypes
    config.response_types = capability.showResponseTypes ? values.responseTypes : []
    config.token_endpoint_auth_method = values.tokenEndpointAuthMethod
    config.require_consent = values.requireConsent
    config.pkce_required = capability.pkce === "required" ? true : values.pkceRequired
    // Always sent, including empty: omitting it would leave a previously set
    // allowlist in place, so the last scope could never be removed. An empty list
    // means "every scope", which the matrix refuses for client_credentials.
    config.allowed_scopes = values.allowedScopes
      .split(",")
      .map((scope) => scope.trim())
      .filter(Boolean)

    config.access_token_lifetime = values.accessTokenLifetime
    config.refresh_token_lifetime = values.refreshTokenLifetime
    config.refresh_token_rotation = values.refreshTokenRotation
    config.multi_resource_refresh_token = values.multiResourceRefreshToken

    // Security overrides — only persisted when set; absent = inherit tenant policy.
    if (values.requiredAcr !== REQUIRED_ACR_INHERIT) {
      config.required_acr = values.requiredAcr
    }
    if (values.idTokenAlg !== ID_TOKEN_ALG_INHERIT) {
      config.id_token_signed_response_alg = values.idTokenAlg
    }
    const idleTimeout = optionalSeconds(values.sessionIdleTimeout)
    if (idleTimeout !== null) {
      config.session_idle_timeout = idleTimeout
    }
    const absoluteTimeout = optionalSeconds(values.sessionAbsoluteTimeout)
    if (absoluteTimeout !== null) {
      config.session_absolute_timeout = absoluteTimeout
    }

    // Exactly one key source, matching RFC 7591 §2 and the server's mapping.
    const trimmedJwksUri = values.jwksUri.trim()
    const trimmedJwks = values.jwks.trim()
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

  const metadata = {
    fields: customFields,
    error: metadataError,
    add: () => { setMetadataDirty(true); addCustomField() },
    update: (id: string, key: string, value: string) => { setMetadataDirty(true); updateCustomField(id, key, value) },
    remove: (id: string) => { setMetadataDirty(true); removeCustomField(id) },
  }

  return { form, metadata, isMetadataDirty, applyClientTypeDefaults, buildConfig }
}

export type ClientMetadataEditor = ReturnType<typeof useClientForm>["metadata"]

/**
 * Sets a client form value from a control the sections render. Like a
 * registered input it marks the form dirty, and re-validates once a submit has
 * shown errors.
 */
export function useSetClientField() {
  const { setValue, formState: { isSubmitted } } = useFormContext<ClientFormData>()
  return <K extends FieldPath<ClientFormData>>(name: K, value: FieldPathValue<ClientFormData, K>) =>
    setValue(name, value, { shouldDirty: true, shouldValidate: isSubmitted })
}
