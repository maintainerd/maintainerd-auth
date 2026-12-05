/**
 * Client Type Capabilities
 *
 * Declarative, per-client-type descriptor that drives the client form. A
 * client's type (SPA / Traditional / Mobile / M2M) determines which OAuth
 * flows, credential model, and application URIs are relevant — mirroring how
 * `provider-config` drives the identity-provider form by provider.
 *
 * This keeps the form free of scattered `if (clientType === ...)` checks: the
 * form reads a single capability object and renders/defaults accordingly. The
 * backend stores these as standard OAuth client settings, so the values here
 * are the well-known OAuth/OIDC defaults for each application type.
 */

import type { ParseKeys } from "i18next"
import i18n from "@/i18n"
import type { ClientType } from "@/services/api/clients/types"
import type { SelectOption } from "@/components/form"

export type PkceMode = "required" | "optional" | "none"

/** A select option whose label is a catalog key, translated where it is rendered. */
export interface OptionDef {
  value: string
  labelKey: ParseKeys
}

/** Translates option definitions into select options in the current language. */
export function localizeOptions(options: OptionDef[]): SelectOption[] {
  return options.map(({ value, labelKey }) => ({ value, label: i18n.t(labelKey) }))
}

export interface ClientTypeCapability {
  /** Card summary shown under the client-type selector. */
  summaryKey: ParseKeys
  /** Public clients cannot hold a secret; confidential clients can. */
  isPublic: boolean
  /** Whether the type uses a browser/redirect-based interactive login. */
  interactive: boolean
  /** PKCE posture: forced on for public interactive clients. */
  pkce: PkceMode
  /** Grant types offered for this type, in display order. */
  grantTypeOptions: OptionDef[]
  /** Sensible default grant selection applied when the type is chosen. */
  defaultGrantTypes: string[]
  /** Response types are irrelevant to non-interactive (M2M) clients. */
  showResponseTypes: boolean
  defaultResponseTypes: string[]
  /** Token endpoint auth methods valid for this type. */
  authMethodOptions: OptionDef[]
  defaultAuthMethod: string
  /** Which Application URI sections apply to this type. */
  showRedirectUris: boolean
  showLogoutUrls: boolean
  /** Extra web origins. Redirect URI origins are always allowed by the server. */
  showCors: boolean
}

const GRANT_AUTH_CODE: OptionDef = { value: "authorization_code", labelKey: "clients.clientTypes.grants.authorizationCode" }
const GRANT_REFRESH: OptionDef = { value: "refresh_token", labelKey: "clients.clientTypes.grants.refreshToken" }
const GRANT_CLIENT_CREDENTIALS: OptionDef = { value: "client_credentials", labelKey: "clients.clientTypes.grants.clientCredentials" }

const PUBLIC_AUTH_METHODS: OptionDef[] = [{ value: "none", labelKey: "clients.clientTypes.authMethods.none" }]

const CONFIDENTIAL_AUTH_METHODS: OptionDef[] = [
  { value: "client_secret_basic", labelKey: "clients.clientTypes.authMethods.clientSecretBasic" },
  { value: "client_secret_post", labelKey: "clients.clientTypes.authMethods.clientSecretPost" },
  { value: "private_key_jwt", labelKey: "clients.clientTypes.authMethods.privateKeyJwt" },
  { value: "client_secret_jwt", labelKey: "clients.clientTypes.authMethods.clientSecretJwt" },
  { value: "tls_client_auth", labelKey: "clients.clientTypes.authMethods.tlsClientAuth" },
  { value: "self_signed_tls_client_auth", labelKey: "clients.clientTypes.authMethods.selfSignedTlsClientAuth" },
]

export const CLIENT_TYPE_CAPABILITIES: Record<ClientType, ClientTypeCapability> = {
  spa: {
    summaryKey: "clients.clientTypes.summaries.spa",
    isPublic: true,
    interactive: true,
    pkce: "required",
    grantTypeOptions: [GRANT_AUTH_CODE, GRANT_REFRESH],
    defaultGrantTypes: ["authorization_code", "refresh_token"],
    showResponseTypes: true,
    defaultResponseTypes: ["code"],
    authMethodOptions: PUBLIC_AUTH_METHODS,
    defaultAuthMethod: "none",
    showRedirectUris: true,
    showLogoutUrls: true,
    showCors: true,
  },

  traditional: {
    summaryKey: "clients.clientTypes.summaries.traditional",
    isPublic: false,
    interactive: true,
    pkce: "optional",
    grantTypeOptions: [GRANT_AUTH_CODE, GRANT_REFRESH],
    defaultGrantTypes: ["authorization_code", "refresh_token"],
    showResponseTypes: true,
    defaultResponseTypes: ["code"],
    authMethodOptions: CONFIDENTIAL_AUTH_METHODS,
    defaultAuthMethod: "client_secret_basic",
    showRedirectUris: true,
    showLogoutUrls: true,
    showCors: false,
  },

  mobile: {
    summaryKey: "clients.clientTypes.summaries.mobile",
    isPublic: true,
    interactive: true,
    pkce: "required",
    grantTypeOptions: [GRANT_AUTH_CODE, GRANT_REFRESH],
    defaultGrantTypes: ["authorization_code", "refresh_token"],
    showResponseTypes: true,
    defaultResponseTypes: ["code"],
    authMethodOptions: PUBLIC_AUTH_METHODS,
    defaultAuthMethod: "none",
    showRedirectUris: true,
    showLogoutUrls: true,
    showCors: false,
  },

  m2m: {
    summaryKey: "clients.clientTypes.summaries.m2m",
    isPublic: false,
    interactive: false,
    pkce: "none",
    grantTypeOptions: [GRANT_CLIENT_CREDENTIALS],
    defaultGrantTypes: ["client_credentials"],
    showResponseTypes: false,
    defaultResponseTypes: [],
    authMethodOptions: CONFIDENTIAL_AUTH_METHODS,
    defaultAuthMethod: "client_secret_basic",
    showRedirectUris: false,
    showLogoutUrls: false,
    showCors: false,
  },
}

export const CLIENT_TYPE_OPTIONS: OptionDef[] = [
  { value: "spa", labelKey: "clients.clientTypes.options.spa" },
  { value: "traditional", labelKey: "clients.clientTypes.options.traditional" },
  { value: "mobile", labelKey: "clients.clientTypes.options.mobile" },
  { value: "m2m", labelKey: "clients.columns.types.m2m" },
]

export function getClientTypeCapability(type: ClientType): ClientTypeCapability {
  return CLIENT_TYPE_CAPABILITIES[type] ?? CLIENT_TYPE_CAPABILITIES.spa
}

/** Whether any Application URI section is relevant for the given type. */
export function hasApplicationUris(cap: ClientTypeCapability): boolean {
  return cap.showRedirectUris || cap.showLogoutUrls
}
