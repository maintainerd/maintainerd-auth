import type { ConsentType, UserConsent } from '@/services/api/account'

/** The newest decision per consent type: the ledger keeps every grant and withdrawal. */
export function currentConsents(ledger: UserConsent[]): UserConsent[] {
  const latest = new Map<ConsentType, UserConsent>()
  for (const entry of ledger) {
    const seen = latest.get(entry.consent_type)
    if (!seen || entry.created_at > seen.created_at) latest.set(entry.consent_type, entry)
  }
  return [...latest.values()]
}
