import { Check } from 'lucide-react'
import { describeScope } from '@/lib/scopes'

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
