import { Check } from 'lucide-react'

/**
 * What each standard scope lets an application do, in words a person reads.
 * API scopes (orders:write, …) have no standard meaning: they are shown by
 * name. One table for consent, device and CIBA approval (UIX-108, UIX-109).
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

interface RequestedAccessProps {
  scopes: string[]
}

/** The list of permissions a request asks for, each described when known. */
export function RequestedAccess({ scopes }: RequestedAccessProps) {
  if (scopes.length === 0) return null
  return (
    <ul className="grid gap-2" aria-label="Requested access">
      {scopes.map((scope) => {
        const description = describeScope(scope)
        return (
          <li key={scope} className="flex items-start gap-3 rounded-md border p-3 text-sm">
            <Check className="mt-0.5 size-4 shrink-0 text-success-text" aria-hidden="true" />
            {description ? (
              <span>{description}</span>
            ) : (
              <span>
                Access <span className="font-mono">{scope}</span>
              </span>
            )}
          </li>
        )
      })}
    </ul>
  )
}
