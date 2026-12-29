import i18n from "@/i18n"
import { formatNumber } from "@/lib/format"

export type ConfigEntry = [string, unknown]

export interface ConfigSection {
  title: string
  description: string
  entries: ConfigEntry[]
}

export const COMMON_CLIENT_CONFIG_KEYS = new Set([
  "access_token_lifetime",
  "access_token_ttl",
  "allowed_logout_urls",
  "allowed_origins",
  "allowed_scopes",
  "claim_mappers",
  "client_authentication_methods",
  "client_secret_expires_at",
  "consent_required",
  "cors_allowed_origins",
  "cors_enabled",
  "default_scopes",
  "grant_types",
  "id_token_lifetime",
  "id_token_signed_response_alg",
  "jwks",
  "jwks_uri",
  "login_uri",
  "logout_uri",
  "multi_resource_refresh_token",
  "mtls_bound_cert_thumbprint",
  "pkce_required",
  "redirect_uris",
  "refresh_token_lifetime",
  "refresh_token_rotation",
  "refresh_token_ttl",
  "require_consent",
  "required_acr",
  "response_types",
  "scope_claim_mappings",
  "session_absolute_timeout",
  "session_idle_timeout",
  "token_endpoint_auth_method",
])

const REGISTRATION_FLOW_KEYS = new Set([
  "grant_types",
  "response_types",
  "token_endpoint_auth_method",
  "client_authentication_methods",
  "allowed_scopes",
  "default_scopes",
  "require_consent",
  "consent_required",
  "pkce_required",
])

const TOKEN_KEYS = new Set([
  "access_token_lifetime",
  "access_token_ttl",
  "refresh_token_lifetime",
  "refresh_token_ttl",
  "id_token_lifetime",
  "refresh_token_rotation",
  "multi_resource_refresh_token",
  "client_secret_expires_at",
])

const URI_AND_CORS_KEYS = new Set([
  "allowed_logout_urls",
  "allowed_origins",
  "cors_allowed_origins",
  "cors_enabled",
  "login_uri",
  "logout_uri",
  "redirect_uris",
])

const SECURITY_KEYS = new Set([
  "required_acr",
  "id_token_signed_response_alg",
  "session_idle_timeout",
  "session_absolute_timeout",
])

const ADVANCED_KEYS = new Set([
  "jwks",
  "jwks_uri",
  "mtls_bound_cert_thumbprint",
  "scope_claim_mappings",
  "claim_mappers",
])

/**
 * Config keys the add/update form OWNS: it rebuilds each one from its own controls
 * on save, including the legacy aliases the server still accepts. Everything else
 * has to be carried through verbatim, because the blob is replaced wholesale and the
 * server clears any mirrored column whose key is absent.
 *
 * The aliases matter: the server resolves `require_pkce` before `pkce_required`, so
 * carrying through a stale alias would override what the form just wrote.
 */
const FORM_OWNED_CONFIG_KEYS = new Set([
  "grant_types",
  "response_types",
  "token_endpoint_auth_method",
  "allowed_scopes",
  "require_consent",
  "consent_required",
  "require_pkce",
  "pkce_required",
  "cors_enabled",
  "access_token_lifetime",
  "access_token_ttl",
  "refresh_token_lifetime",
  "refresh_token_ttl",
  "refresh_token_rotation",
  "multi_resource_refresh_token",
  "required_acr",
  "id_token_signed_response_alg",
  "session_idle_timeout",
  "session_idle_timeout_seconds",
  "session_absolute_timeout",
  "session_absolute_timeout_seconds",
  "jwks",
  "jwks_uri",
  // Rebuilt by the metadata editor.
  "custom",
])

/**
 * Returns the config entries the form must resend unchanged — the mTLS thumbprint,
 * claim mappings, and the legacy URI lists. Without this, saving the form silently
 * revokes them.
 *
 * Scoped to KNOWN keys on purpose. An unrecognized key is picked up by
 * getClientMetadata and re-emitted under `custom` by the metadata editor, so
 * carrying it through here as well would both duplicate it and make a deleted
 * metadata field immortal.
 */
export function getPassthroughClientConfig(
  config: Record<string, unknown>,
): Record<string, unknown> {
  const passthrough: Record<string, unknown> = {}
  Object.entries(config).forEach(([key, value]) => {
    if (
      COMMON_CLIENT_CONFIG_KEYS.has(key) &&
      !FORM_OWNED_CONFIG_KEYS.has(key) &&
      value !== undefined
    ) {
      passthrough[key] = value
    }
  })
  return passthrough
}

function collectEntries(config: Record<string, unknown>, keys: Set<string>): ConfigEntry[] {
  return Object.entries(config).filter(([key]) => keys.has(key))
}

export function getClientConfigSections(config: Record<string, unknown>): ConfigSection[] {
  const commonConfig = getKnownClientConfig(config)

  return [
    {
      title: i18n.t("clients.configSections.authorizationFlow.title"),
      description: i18n.t("clients.configSections.authorizationFlow.description"),
      entries: collectEntries(commonConfig, REGISTRATION_FLOW_KEYS),
    },
    {
      title: i18n.t("clients.configSections.tokenSettings.title"),
      description: i18n.t("clients.configSections.tokenSettings.description"),
      entries: collectEntries(commonConfig, TOKEN_KEYS),
    },
    {
      title: i18n.t("clients.configSections.stepUpSession.title"),
      description: i18n.t("clients.configSections.stepUpSession.description"),
      entries: collectEntries(commonConfig, SECURITY_KEYS),
    },
    {
      title: i18n.t("clients.configSections.uriCors.title"),
      description: i18n.t("clients.configSections.uriCors.description"),
      entries: collectEntries(commonConfig, URI_AND_CORS_KEYS),
    },
    {
      title: i18n.t("clients.configSections.advancedSecurity.title"),
      description: i18n.t("clients.configSections.advancedSecurity.description"),
      entries: collectEntries(commonConfig, ADVANCED_KEYS),
    },
  ].filter((section) => section.entries.length > 0)
}

export function getClientMetadataEntries(config: Record<string, unknown>): ConfigEntry[] {
  return Object.entries(getClientMetadata(config))
}

export function getClientMetadata(config: Record<string, unknown>): Record<string, unknown> {
  const metadata: Record<string, unknown> = {}

  Object.entries(config).forEach(([key, value]) => {
    if (key === "custom" && isRecord(value)) {
      Object.entries(value).forEach(([customKey, customValue]) => {
        if (!COMMON_CLIENT_CONFIG_KEYS.has(customKey)) {
          metadata[customKey] = customValue
        }
      })
      return
    }

    if (!COMMON_CLIENT_CONFIG_KEYS.has(key)) {
      metadata[key] = value
    }
  })

  return metadata
}

function getKnownClientConfig(config: Record<string, unknown>): Record<string, unknown> {
  const commonConfig: Record<string, unknown> = {}

  Object.entries(config).forEach(([key, value]) => {
    if (key !== "custom" && COMMON_CLIENT_CONFIG_KEYS.has(key)) {
      commonConfig[key] = value
    }
  })

  const custom = config.custom
  if (isRecord(custom)) {
    Object.entries(custom).forEach(([key, value]) => {
      if (COMMON_CLIENT_CONFIG_KEYS.has(key) && commonConfig[key] === undefined) {
        commonConfig[key] = value
      }
    })
  }

  return commonConfig
}

/** A length of time in the largest unit that fits, with the stored seconds: "1 hour (3600 seconds)". */
export function formatSecondsValue(value: number): string {
  if (value > 0 && value % 86400 === 0) return i18n.t("clients.information.secondsDays", { value, count: value / 86400 })
  if (value > 0 && value % 3600 === 0) return i18n.t("clients.information.secondsHours", { value, count: value / 3600 })
  if (value > 0 && value % 60 === 0) return i18n.t("clients.information.secondsMinutes", { value, count: value / 60 })
  return i18n.t("clients.information.seconds", { value })
}

/** "1 hour", "7 days": the same length for a short summary. */
export function shortDuration(seconds: number): string {
  const [size, unit] = ([[86400, "day"], [3600, "hour"], [60, "minute"]] as const).find(([length]) => seconds > 0 && seconds % length === 0) ?? [1, "second"]
  return formatNumber(seconds / size, { style: "unit", unit, unitDisplay: "long" })
}

/** What a setting is called in plain words, or nothing for one this console does not know. */
export function clientConfigName(key: string): string | undefined {
  const path = `clients.config.names.${key}`
  return i18n.exists(path) ? i18n.t(path as "clients.config.names.grant_types") : undefined
}

const DURATION_KEY = /_(lifetime|ttl|timeout)$/

/** The value of one setting: lengths of time are written out, the rest as it is stored. */
export function formatClientConfigEntry([key, value]: ConfigEntry): string {
  return DURATION_KEY.test(key) && Number.isInteger(Number(value)) && value !== "" && value !== null
    ? formatSecondsValue(Number(value))
    : formatClientConfigValue(value)
}

export function formatClientConfigValue(value: unknown): string {
  if (value === null || value === undefined || value === "") return ""
  if (typeof value === "boolean") return value ? i18n.t("clients.configValue.enabled") : i18n.t("clients.configValue.disabled")
  if (Array.isArray(value)) return value.join(", ")
  if (typeof value === "object") return JSON.stringify(value)
  return String(value)
}

export function parseBooleanConfigValue(value: unknown, fallback = false): boolean {
  if (typeof value === "boolean") return value
  if (typeof value === "string") {
    if (value.toLowerCase() === "true") return true
    if (value.toLowerCase() === "false") return false
  }
  return fallback
}

export function parseNumberConfigValue(value: unknown, fallback: number): number {
  const parsed = Number(value)
  return Number.isFinite(parsed) ? parsed : fallback
}

export function parseStringArrayConfigValue(value: unknown, fallback: string[] = []): string[] {
  if (Array.isArray(value)) {
    return value.map(String).map((item) => item.trim()).filter(Boolean)
  }

  if (typeof value === "string") {
    const trimmed = value.trim()
    if (!trimmed) return fallback

    if (trimmed.startsWith("[") && trimmed.endsWith("]")) {
      try {
        const parsed: unknown = JSON.parse(trimmed)
        if (Array.isArray(parsed)) {
          return parsed.map(String).map((item) => item.trim()).filter(Boolean)
        }
      } catch {
        // Fall through to comma-separated parsing.
      }
    }

    return trimmed.split(",").map((item) => item.trim()).filter(Boolean)
  }

  return fallback
}

export function parseStringConfigValue(value: unknown, fallback = ""): string {
  if (typeof value === "string") return value
  if (value === null || value === undefined) return fallback
  return String(value)
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value)
}
