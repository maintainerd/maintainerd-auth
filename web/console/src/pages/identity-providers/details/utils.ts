import { PROVIDER_LABELS } from '@/components/provider-config'
import i18n from '@/i18n'

/**
 * Get provider display name
 */
export function getProviderDisplayName(provider: string, isSystem: boolean): string {
  if (isSystem) return i18n.t('identityProviders.builtInAuthentication')

  return PROVIDER_LABELS[provider] || provider
}
