/**
 * What each standard scope lets an application do, in words a person reads.
 * API scopes (orders:write, …) have no standard meaning and are shown by name.
 * One table for consent, device and CIBA approval and connected apps
 * (UIX-108, UIX-109).
 */
import i18n from '@/i18n'

const SCOPE_COPY = {
  openid: 'components.scopes.openid',
  profile: 'components.scopes.profile',
  email: 'components.scopes.email',
  phone: 'components.scopes.phone',
  address: 'components.scopes.address',
  offline_access: 'components.scopes.offlineAccess',
} as const

function hasCopy(scope: string): scope is keyof typeof SCOPE_COPY {
  return Object.hasOwn(SCOPE_COPY, scope)
}

export function describeScope(scope: string): string | undefined {
  return hasCopy(scope) ? i18n.t(SCOPE_COPY[scope]) : undefined
}
