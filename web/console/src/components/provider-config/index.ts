/**
 * Provider Configuration
 * Shared, provider-aware config UI for identity and social provider forms.
 */

export {
  PROVIDER_LABELS,
  PROVIDER_SELECT_OPTIONS,
  getPromotedProviderFieldKeys,
  getProviderConnectionSchema,
  getProviderConfigSchema,
  getProviderFieldKeys,
  getProviderKind,
  getPrefillIssuer,
  isOAuth2OnlyProvider,
  type ProviderConnectionSchema,
} from "./providerConfigSchemas"
export { useProviderConfig,  } from "./useProviderConfig"
export { ProviderConfigSection, ProviderConfigFields } from "./ProviderConfigSection"
export { ProviderLogo,  } from "./ProviderLogo"
export { getProviderBrand,  } from "./providerBrand"
