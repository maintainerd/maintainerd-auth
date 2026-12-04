import type { SelectOption } from "@/components/form"

export type SMSProviderMeta = {
  value: string
  label: string
  accountSidLabel?: string
  authTokenLabel?: string
  showFromNumber: boolean
  showSenderId: boolean
  noCredentials?: boolean
}

export const SMS_PROVIDERS: SMSProviderMeta[] = [
  { value: "twilio", label: "Twilio", accountSidLabel: "Account SID", authTokenLabel: "Auth Token", showFromNumber: true, showSenderId: false },
  { value: "sns", label: "AWS SNS", accountSidLabel: "Access Key ID", authTokenLabel: "Secret Access Key", showFromNumber: false, showSenderId: true },
  { value: "vonage", label: "Vonage", accountSidLabel: "API Key", authTokenLabel: "API Secret", showFromNumber: true, showSenderId: true },
  { value: "log", label: "Log (testing)", showFromNumber: false, showSenderId: false, noCredentials: true },
]

// The backend says which providers it accepts; without that answer, offer only
// the production providers (never the development-only "log").
export function smsProviderOptions(allowed: string[] | undefined, current?: string): SelectOption[] {
  return SMS_PROVIDERS
    .filter((p) => (allowed ? allowed.includes(p.value) : p.value !== "log") || p.value === current)
    .map((p) => ({ value: p.value, label: p.label }))
}
