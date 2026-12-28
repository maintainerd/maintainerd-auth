import { useEffect, useState } from 'react'
import { Download, Trash2 } from 'lucide-react'
import { Link } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import AccountLayout from '@/components/layout/AccountLayout'
import { SettingsCard } from '@/components/card'
import { SettingsActionRow } from '@/components/settings'
import { Button } from '@maintainerd/maintainerd-ui'
import { useToast } from '@/hooks/useToast'
import { useMutateOnce } from '@maintainerd/auth-platform/hooks/useSubmitOnce'
import { useRequestDataExport } from '@/hooks/useAccount'
import { ConsentsCard } from './ConsentsCard'

export default function AccountDataPage() {
  const { t } = useTranslation()
  const { showError } = useToast()
  const [exportFile, setExportFile] = useState<{ href: string; name: string } | null>(null)

  const exportMutation = useRequestDataExport({
    // The server answers with the data itself, so it is ready to save now (IDP-046).
    onSuccess: (data) =>
      setExportFile({
        href: URL.createObjectURL(new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' })),
        name: `account-data-${new Date().toISOString().slice(0, 10)}.json`,
      }),
    onError: (err) => showError(err, t('account.data.export.error')),
  })

  // A second click while the request is in flight is ignored (UIX-306).
  const requestExport = useMutateOnce(exportMutation.mutateAsync)

  // The blob holds personal data: let it go with the page.
  const href = exportFile?.href
  useEffect(() => () => {
    if (href) URL.revokeObjectURL(href)
  }, [href])

  return (
    <AccountLayout title={t('account.data.title')}>
      <div className="grid grid-cols-1 gap-6">
        <SettingsCard
          title={t('account.data.export.title')}
          description={t('account.data.export.description')}
          icon={Download}
          contentClassName="space-y-2"
        >
          {exportFile ? (
            <div role="status" className="space-y-1 rounded-md border border-success/30 bg-success-subtle p-3 text-sm text-success-text">
              <p>{t('account.data.export.ready')}</p>
              <a href={exportFile.href} download={exportFile.name} className="font-medium underline">
                {t('account.data.export.download')}
              </a>
            </div>
          ) : (
            <SettingsActionRow
              icon={Download}
              title={t('account.data.export.rowTitle')}
              description={t('account.data.export.rowDescription')}
              action={(
              <Button
                variant="outline"
                onClick={() => void requestExport()}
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
