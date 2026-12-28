import { useNavigate } from 'react-router-dom'
import { AtSign, KeyRound, Phone, Mail } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import AccountLayout from '@/components/layout/AccountLayout'
import { SettingsCard } from '@/components/card'
import { SettingsActionRow } from '@/components/settings'
import { useAuth } from '@/hooks/useAuth'

/**
 * Security hub.
 *
 * Each credential change is its own route rather than a modal. A dialog cannot
 * be linked to, survives neither a reload nor the browser back button, and
 * cramps the password form's live policy checklist — on a phone a modal taller
 * than the viewport is worse still. The forms share SecurityFormPage so their
 * chrome and responsive behaviour stay identical.
 */
export default function AccountSecurityPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { account } = useAuth()

  return (
    <AccountLayout title={t('account.security.title')}>
      <SettingsCard
        title={t('account.security.hub.title')}
        description={t('account.security.hub.description')}
        icon={AtSign}
        contentClassName="space-y-2"
      >
        <div className="space-y-2">
          <SettingsActionRow
            icon={Mail}
            title={t('account.security.hub.email.title')}
            description={account?.email || t('account.security.hub.email.description')}
            actionLabel={t('account.security.hub.change')}
            onAction={() => navigate('/account/security/email')}
          />
          <SettingsActionRow
            icon={AtSign}
            title={t('account.security.hub.username.title')}
            description={account?.username || t('account.security.hub.username.description')}
            actionLabel={t('account.security.hub.change')}
            onAction={() => navigate('/account/security/username')}
          />
          <SettingsActionRow
            icon={Phone}
            title={t('account.security.hub.phone.title')}
            description={account?.phone || t('account.security.hub.phone.description')}
            actionLabel={account?.phone ? t('account.security.hub.change') : t('account.security.hub.phone.add')}
            onAction={() => navigate('/account/phone')}
          />
          <SettingsActionRow
            icon={KeyRound}
            title={t('account.security.hub.password.title')}
            description={t('account.security.hub.password.description')}
            actionLabel={t('account.security.hub.change')}
            onAction={() => navigate('/account/security/password')}
          />
        </div>
      </SettingsCard>
    </AccountLayout>
  )
}
