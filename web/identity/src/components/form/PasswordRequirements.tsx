/**
 * Live password requirements checklist.
 *
 * Renders the tenant's password policy as a checklist that ticks off in real
 * time as the user types. The composition rules evaluate locally
 * (passwordRules.ts, mirroring the schema); once they pass, the server applies
 * the rest of the enforced policy (strength score, common passwords, your own
 * name or email) so a fully ticked list is a password the server accepts
 * (UIX-113). Only the breach check is left for submit.
 */
import { Check, Info, Loader2, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import type { PasswordConfigPublic } from '@/services/api/tenants/types'
import { cn } from '@maintainerd/maintainerd-ui'
import { buildPasswordRules } from './passwordRules'
import { usePasswordCheck } from './usePasswordCheck'

export interface PasswordRequirementsProps {
  password: string
  config?: PasswordConfigPublic
  /** Who the password belongs to, so "must not contain your email" is checked. */
  identity?: { email?: string; username?: string }
  className?: string
}

function sentence(message: string): string {
  return message.charAt(0).toUpperCase() + message.slice(1)
}

export function PasswordRequirements({ password, config, identity, className }: PasswordRequirementsProps) {
  const { t } = useTranslation()
  const rules = buildPasswordRules(password, config)
  const localOk = rules.every((rule) => rule.met)
  const { result, checking } = usePasswordCheck(password, identity, localOk)
  const minScore = result?.min_strength_score ?? config?.min_strength_score ?? 0

  const serverRows: { label: string; met: boolean; pending?: boolean }[] = []
  if (minScore > 0) {
    serverRows.push({
      label: t('components.passwordRequirements.hardToGuess'),
      met: !!result && result.strength_score >= minScore,
      pending: localOk && checking,
    })
  }
  // Anything else the server refuses (a common password, your own name or
  // email) is shown in its words, next to the field, before submit.
  if (result && !result.valid && result.message && !/strength score/i.test(result.message)) {
    serverRows.push({ label: sentence(result.message), met: false })
  }

  return (
    // No outer margin: this renders inside a field's footer slot, where the
    // surrounding gap already provides the separation.
    <ul className={cn('flex flex-col gap-1', className)} aria-live="polite">
      {[...rules, ...serverRows].map((rule) => (
        <li
          key={rule.label}
          className={cn(
            'flex items-center gap-2 text-xs transition-colors',
            rule.met ? 'text-success-text' : 'text-muted-foreground',
          )}
        >
          {'pending' in rule && rule.pending ? (
            <Loader2 className="size-3.5 shrink-0 animate-spin" aria-hidden="true" />
          ) : rule.met ? (
            <Check className="size-3.5 shrink-0" aria-hidden="true" />
          ) : (
            <X className="size-3.5 shrink-0 text-muted-foreground/60" aria-hidden="true" />
          )}
          <span>
            {rule.label}
            <span className="sr-only">{rule.met ? t('components.passwordRequirements.met') : t('components.passwordRequirements.notMet')}</span>
          </span>
        </li>
      ))}
      {config?.check_hibp && (
        <li className="mt-1 flex items-start gap-2 text-xs text-muted-foreground">
          <Info className="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
          <span>{t('components.passwordRequirements.breachCheck')}</span>
        </li>
      )}
    </ul>
  )
}

