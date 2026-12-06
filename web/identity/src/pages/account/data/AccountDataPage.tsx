import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Download, Trash2 } from 'lucide-react'
import { Link } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import AccountLayout from '@/components/layout/AccountLayout'
import { SettingsCard } from '@/components/card'
import { SettingsActionRow } from '@/components/settings'
import { Button } from '@maintainerd/maintainerd-ui'
import { useToast } from '@/hooks/useToast'
import { requestDataExport } from '@/services/api/account'
import { ConsentsCard } from './ConsentsCard'

export default function AccountDataPage() {
  const { t } = useTranslation()
  const { showError } = useToast()
  const [exportResult, setExportResult] = useState<{ download_url?: string; message?: string } | null>(null)

  const exportMutation = useMutation({
    mutationFn: requestDataExport,
    onSuccess: (result) => setExportResult(result),
    onError: (err) => showError(err, t('account.data.export.error')),
  })

  return (
    <AccountLayout title={t('account.data.title')}>
      <div className="grid gap-6">
        <SettingsCard
          title={t('account.data.export.title')}
          description={t('account.data.export.description')}
          icon={Download}
          contentClassName="space-y-2"
        >
          {exportResult ? (
            <div className="rounded-md border border-success/30 bg-success-subtle p-3">
              {exportResult.download_url ? (
                <a
                  href={exportResult.download_url}
                  className="text-sm font-medium text-success-text underline"
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  {t('account.data.export.download')}
                </a>
              ) : (
                <p className="text-sm text-success-text">
                  {exportResult.message ?? t('account.data.export.preparing')}
                </p>
              )}
            </div>
          ) : (
            <SettingsActionRow
              icon={Download}
              title={t('account.data.export.rowTitle')}
              description={t('account.data.export.rowDescription')}
              action={(
              <Button
                variant="outline"
                onClick={() => exportMutation.mutate()}
                disabled={exportMutation.isPending}
              >
                {exportMutation.isPending ? t('account.data.export.requesting') : t('account.data.export.request')}
              </Button>
              )}
            />
          )}
        </SettingsCard>

        <ConsentsCard />

        <SettingsCard
          title={t('account.data.delete.title')}
          description={t('account.data.delete.description')}
          icon={Trash2}
          className="border-destructive/30"
          contentClassName="space-y-2"
        >
          <SettingsActionRow
            icon={Trash2}
            title={t('account.data.delete.title')}
            description={t('account.data.delete.rowDescription')}
            action={(
              <Button variant="destructive" asChild>
                <Link to="/account/delete">{t('account.data.delete.action')}</Link>
              </Button>
            )}
          />
        </SettingsCard>
      </div>
    </AccountLayout>
  )
}
