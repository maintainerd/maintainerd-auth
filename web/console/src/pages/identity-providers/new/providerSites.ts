import type { ProviderOption } from "@/services/api/identity-providers/types"

/** Where the keys of each provider are made. */
export const PROVIDER_SITES: Partial<Record<ProviderOption, string>> = {
  google: "https://console.cloud.google.com/apis/credentials",
  microsoft: "https://entra.microsoft.com",
  github: "https://github.com/settings/developers",
  gitlab: "https://gitlab.com/-/user_settings/applications",
  facebook: "https://developers.facebook.com/apps",
  linkedin: "https://www.linkedin.com/developers/apps",
  twitter: "https://developer.x.com/en/portal/dashboard",
  auth0: "https://manage.auth0.com",
  cognito: "https://console.aws.amazon.com/cognito",
}

/** The providers in the order a new one is most often picked. */
export const PROVIDER_CHOICES: ProviderOption[] = [
  "google", "microsoft", "github", "gitlab", "facebook", "linkedin", "twitter", "auth0", "cognito", "maintainerd", "saml",
]
