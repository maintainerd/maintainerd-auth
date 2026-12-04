/**
 * What each standard scope lets an application do, in words a person reads.
 * API scopes (orders:write, …) have no standard meaning and are shown by name.
 * One table for consent, device and CIBA approval and connected apps
 * (UIX-108, UIX-109).
 */
const SCOPE_COPY: Record<string, string> = {
  openid: 'Sign you in with your account',
  profile: 'See your name and profile details',
  email: 'See your email address',
  phone: 'See your phone number',
  address: 'See your postal address',
  offline_access: 'Stay signed in and access your account while you are away',
}

export function describeScope(scope: string): string | undefined {
  return SCOPE_COPY[scope]
}
