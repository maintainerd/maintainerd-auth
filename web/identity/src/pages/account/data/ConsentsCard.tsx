import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { FileCheck } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { SettingsCard } from '@/components/card'
import { SettingsActionRow } from '@/components/settings'
import { Button } from '@maintainerd/maintainerd-ui'
import { useToast } from '@/hooks/useToast'
import { fetchConsents, withdrawConsent, type ConsentType } from '@/services/api/account'
import { currentConsents } from './currentConsents'
import { ListSkeleton } from '@/components/details'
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
  const queryClient = useQueryClient()
  const { showError, showSuccess } = useToast()
  const { data: ledger = [], isLoading } = useQuery({ queryKey: ['account', 'consents'], queryFn: fetchConsents })
  const withdraw = useMutation({
    mutationFn: (type: ConsentType) => withdrawConsent(type),
    onSuccess: () => {
      showSuccess(t('account.data.consents.withdrawn'))
      queryClient.invalidateQueries({ queryKey: ['account', 'consents'] })
    },
    onError: (err) => showError(err, t('account.data.consents.withdrawError')),
  })
  const consents = currentConsents(ledger)

  return (
    <SettingsCard title={t('account.data.consents.title')} description={t('account.data.consents.description')} icon={FileCheck} contentClassName="space-y-2">
      {isLoading && <ListSkeleton rows={2} label={t('account.data.consents.loading')} />}
      {!isLoading && consents.length === 0 && <p className="text-sm text-muted-foreground">{t('account.data.consents.empty')}</p>}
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
              onClick={() => withdraw.mutate(consent.consent_type)}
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
