import { FileCheck } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { SettingsCard } from '@/components/card'
import { SettingsActionRow } from '@/components/settings'
import { LoadFailed } from '@/components/LoadFailed'
import { Button, ListSkeleton } from '@maintainerd/maintainerd-ui'
import { useToast } from '@/hooks/useToast'
import { useMutateOnce } from '@maintainerd/auth-platform/hooks/useSubmitOnce'
import { useConsents, useWithdrawConsent } from '@/hooks/useAccount'
import type { ConsentType } from '@/services/api/account'
import { currentConsents } from './currentConsents'
import { formatDateTime } from '@/lib/format'

const CONSENT_LABEL_KEYS = {
  terms_of_service: 'account.data.consents.types.termsOfService',
  privacy_policy: 'account.data.consents.types.privacyPolicy',
  data_processing: 'account.data.consents.types.dataProcessing',
} as const satisfies Record<ConsentType, string>

/**
 * Privacy consents the user gave, with withdrawal as easy as giving them
 * (GDPR Art. 7(3), UIX-115).
 */
export function ConsentsCard() {
  const { t } = useTranslation()
  const { showError, showSuccess } = useToast()
  const { data: ledger = [], isLoading, isError, refetch } = useConsents()
  const withdraw = useWithdrawConsent({
    onSuccess: () => showSuccess(t('account.data.consents.withdrawn')),
    onError: (err) => showError(err, t('account.data.consents.withdrawError')),
  })
  const consents = currentConsents(ledger)
  // A second click while the request is in flight is ignored (UIX-306).
  const withdrawOnce = useMutateOnce(withdraw.mutateAsync)

  return (
    <SettingsCard title={t('account.data.consents.title')} description={t('account.data.consents.description')} icon={FileCheck} contentClassName="space-y-2">
      {isLoading && <ListSkeleton rows={2} label={t('account.data.consents.loading')} />}
      {isError && <LoadFailed onRetry={() => void refetch()} />}
      {!isLoading && !isError && consents.length === 0 && <p className="text-sm text-muted-foreground">{t('account.data.consents.empty')}</p>}
      {consents.map((consent) => (
        <SettingsActionRow
          key={consent.consent_type}
          icon={FileCheck}
          title={consent.consent_type in CONSENT_LABEL_KEYS ? t(CONSENT_LABEL_KEYS[consent.consent_type]) : consent.consent_type}
          description={t(consent.policy_version ? 'account.data.consents.statusWithVersion' : 'account.data.consents.status', {
            accepted: String(consent.accepted),
            date: formatDateTime(consent.created_at, 'dateNumeric'),
            version: consent.policy_version,
          })}
          action={consent.accepted ? (
            <Button
              variant="outline"
              onClick={() => void withdrawOnce(consent.consent_type)}
              disabled={withdraw.isPending}
            >
              {t('account.data.consents.withdraw')}
            </Button>
          ) : undefined}
        />
      ))}
    </SettingsCard>
  )
}
