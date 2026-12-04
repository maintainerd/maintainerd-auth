import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { FileCheck } from 'lucide-react'
import { SettingsCard } from '@/components/card'
import { SettingsActionRow } from '@/components/settings'
import { Button } from '@/components/ui/button'
import { useToast } from '@/hooks/useToast'
import { fetchConsents, withdrawConsent, type ConsentType, type UserConsent } from '@/services/api/account'

const CONSENT_LABELS: Record<ConsentType, string> = {
  terms_of_service: 'Terms of service',
  privacy_policy: 'Privacy policy',
  data_processing: 'Data processing',
}

/** The newest decision per consent type: the ledger keeps every grant and withdrawal. */
export function currentConsents(ledger: UserConsent[]): UserConsent[] {
  const latest = new Map<ConsentType, UserConsent>()
  for (const entry of ledger) {
    const seen = latest.get(entry.consent_type)
    if (!seen || entry.created_at > seen.created_at) latest.set(entry.consent_type, entry)
  }
  return [...latest.values()]
}

/**
 * Privacy consents the user gave, with withdrawal as easy as giving them
 * (GDPR Art. 7(3), UIX-115).
 */
export function ConsentsCard() {
  const queryClient = useQueryClient()
  const { showError, showSuccess } = useToast()
  const { data: ledger = [], isLoading } = useQuery({ queryKey: ['account', 'consents'], queryFn: fetchConsents })
  const withdraw = useMutation({
    mutationFn: (type: ConsentType) => withdrawConsent(type),
    onSuccess: () => {
      showSuccess('Consent withdrawn')
      queryClient.invalidateQueries({ queryKey: ['account', 'consents'] })
    },
    onError: (err) => showError(err, 'Could not withdraw consent'),
  })
  const consents = currentConsents(ledger)

  return (
    <SettingsCard title="Privacy consents" description="What you agreed to, and when." icon={FileCheck} contentClassName="space-y-2">
      {isLoading && <p className="text-sm text-muted-foreground">Loading consents…</p>}
      {!isLoading && consents.length === 0 && <p className="text-sm text-muted-foreground">You have not given any consents.</p>}
      {consents.map((consent) => (
        <SettingsActionRow
          key={consent.consent_type}
          icon={FileCheck}
          title={CONSENT_LABELS[consent.consent_type] ?? consent.consent_type}
          description={`${consent.accepted ? 'Given' : 'Withdrawn'} ${new Date(consent.created_at).toLocaleDateString()}${consent.policy_version ? ` · version ${consent.policy_version}` : ''}`}
          action={consent.accepted ? (
            <Button
              variant="outline"
              onClick={() => withdraw.mutate(consent.consent_type)}
              disabled={withdraw.isPending}
            >
              Withdraw
            </Button>
          ) : undefined}
        />
      ))}
    </SettingsCard>
  )
}
