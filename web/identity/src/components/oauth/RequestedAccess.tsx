import { Check } from 'lucide-react'
import { Trans, useTranslation } from 'react-i18next'
import { describeScope } from '@/lib/scopes'

interface RequestedAccessProps {
  scopes: string[]
}

/** The list of permissions a request asks for, each described when known. */
export function RequestedAccess({ scopes }: RequestedAccessProps) {
  const { t } = useTranslation()
  if (scopes.length === 0) return null
  return (
    <ul className="grid gap-2" aria-label={t('components.requestedAccess.label')}>
      {scopes.map((scope) => {
        const description = describeScope(scope)
        return (
          <li key={scope} className="flex items-start gap-3 rounded-md border p-3 text-sm">
            <Check className="mt-0.5 size-4 shrink-0 text-success-text" aria-hidden="true" />
            {description ? (
              <span>{description}</span>
            ) : (
              <span>
                <Trans
                  i18nKey="components.requestedAccess.scope"
                  values={{ scope }}
                  components={{ code: <span className="font-mono" /> }}
                />
              </span>
            )}
          </li>
        )
      })}
    </ul>
  )
}
