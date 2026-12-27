import type { SelectOption } from "@/components/form"
import i18n from "@/i18n"

export type SMSProviderId = "twilio" | "sns" | "vonage" | "log"

export type SMSProviderMeta = {
  value: SMSProviderId
  showFromNumber: boolean
  showSenderId: boolean
  showRegion?: boolean
}

export const SMS_PROVIDERS: SMSProviderMeta[] = [
  { value: "twilio", showFromNumber: true, showSenderId: false },
  { value: "sns", showFromNumber: false, showSenderId: true, showRegion: true },
  { value: "vonage", showFromNumber: true, showSenderId: true },
  { value: "log", showFromNumber: false, showSenderId: false },
]

function isSMSProviderId(value: string): value is SMSProviderId {
  return SMS_PROVIDERS.some((p) => p.value === value)
}

/** The provider's display name, or the raw value for one this console does not know. */
export function smsProviderLabel(value: string): string {
  return isSMSProviderId(value) ? i18n.t(`messaging.smsProviders.${value}.label`) : value
}

/** The provider's credential field names; null for a provider that takes none. */
export function smsCredentialLabels(meta: SMSProviderMeta) {
  if (meta.value === "log") return null
  const id = meta.value
  return {
    accountSid: i18n.t(`messaging.smsProviders.${id}.accountSid`),
    authToken: i18n.t(`messaging.smsProviders.${id}.authToken`),
    /** The secret's name inside a sentence ("Enter auth token"). */
    authTokenInSentence: i18n.t(`messaging.smsProviders.${id}.authTokenInSentence`),
  }
}

// The backend says which providers it accepts; without that answer, offer only
// the production providers (never the development-only "log").
export function smsProviderOptions(allowed: string[] | undefined, current?: string): SelectOption[] {
  return SMS_PROVIDERS
    .filter((p) => (allowed ? allowed.includes(p.value) : p.value !== "log") || p.value === current)
    .map((p) => ({ value: p.value, label: smsProviderLabel(p.value) }))
}
