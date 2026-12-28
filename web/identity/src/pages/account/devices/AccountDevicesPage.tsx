import { useState } from 'react'
import { MonitorSmartphone, Trash2, Globe, MapPin, Clock, Calendar, ShieldCheck } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import AccountLayout from '@/components/layout/AccountLayout'
import { LoadFailed } from '@/components/LoadFailed'
import { SettingsCard } from '@/components/card'
import { Button, ListSkeleton } from '@maintainerd/maintainerd-ui'
import { ListingItemCard, ListingItemMeta } from '@/components/details'
import { useToast } from '@/hooks/useToast'
import { useMutateOnce } from '@maintainerd/auth-platform/hooks/useSubmitOnce'
import { formatDateTime } from '@/lib/format'
import { formatUserAgent } from '@maintainerd/auth-platform/lib/userAgent'
import { useRevokeTrustedDevice, useTrustedDevices } from '@/hooks/useAccount'
import type { TrustedDevice } from '@/services/api/account'

function DeviceRow({
  device,
  onRevoke,
  revoking,
}: {
  device: TrustedDevice
  onRevoke: (uuid: string) => void
  revoking: boolean
}) {
  const { t } = useTranslation()
  const [confirming, setConfirming] = useState(false)
  const label = device.device_name || formatUserAgent(device.user_agent)

  return (
    <li>
      <ListingItemCard
        icon={MonitorSmartphone}
        className="items-start p-3"
        actionClassName="flex shrink-0 items-center gap-2"
        action={confirming ? (
          <>
            <Button
              size="sm"
              variant="destructive"
              className="h-9 sm:h-7 text-xs"
              disabled={revoking}
              onClick={() => {
                onRevoke(device.uuid)
                setConfirming(false)
              }}
            >
              {t('account.devices.confirmRevoke')}
            </Button>
            <Button
              size="sm"
              variant="outline"
              className="h-9 sm:h-7 text-xs"
              onClick={() => setConfirming(false)}
            >
              {t('common.actions.cancel')}
            </Button>
          </>
        ) : (
          <Button
            size="sm"
            variant="ghost"
            className="h-9 sm:h-7 gap-1 text-xs text-destructive hover:text-destructive"
            disabled={revoking}
            onClick={() => setConfirming(true)}
          >
            <Trash2 className="size-3" />
            {t('account.devices.revoke')}
          </Button>
        )}
      >
        <div className="min-w-0 space-y-1">
          <div className="flex flex-wrap items-center gap-2">
            <p className="truncate text-sm font-medium" title={device.user_agent ?? undefined}>
              {label}
            </p>
            {device.current && (
              <span className="inline-flex items-center rounded-full bg-info-subtle px-2 py-0.5 text-xs font-medium text-info-text">
                {t('account.devices.thisDevice')}
              </span>
            )}
          </div>
          <ListingItemMeta>
            {device.location && (
              <span className="inline-flex items-center gap-1">
                <MapPin className="size-3" />
                {device.location}
              </span>
            )}
            {device.ip_address && (
              <span className="inline-flex items-center gap-1 font-mono">
                <Globe className="size-3" />
                <span className="break-all">{device.ip_address}</span>
              </span>
            )}
            <span className="inline-flex items-center gap-1">
              <Clock className="size-3" />
              {t('account.devices.lastUsed', { date: formatDateTime(device.last_seen_at, 'dateTimeNumeric') })}
            </span>
            <span className="inline-flex items-center gap-1">
              <Calendar className="size-3" />
              {t('account.devices.trusted', { date: formatDateTime(device.created_at, 'dateTimeNumeric') })}
            </span>
            {device.trusted_until && (
              <span className="inline-flex items-center gap-1">
                <ShieldCheck className="size-3" />
                {t('account.devices.expires', { date: formatDateTime(device.trusted_until, 'dateTimeNumeric') })}
              </span>
            )}
          </ListingItemMeta>
        </div>
      </ListingItemCard>
    </li>
  )
}

export default function AccountDevicesPage() {
  const { t } = useTranslation()
  const { showError, showSuccess } = useToast()

  const { data: devices = [], isLoading, isError, refetch } = useTrustedDevices()

  const revokeMutation = useRevokeTrustedDevice({
    onSuccess: () => showSuccess(t('account.devices.revoked')),
    onError: (err) => showError(err, t('account.devices.revokeError')),
  })

  // A second click while the request is in flight is ignored (UIX-306).
  const revoke = useMutateOnce(revokeMutation.mutateAsync)

  return (
    <AccountLayout title={t('account.devices.title')}>
      <SettingsCard
        title={t('account.devices.cardTitle')}
        description={t('account.devices.cardDescription')}
        icon={MonitorSmartphone}
      >
        {isLoading && <ListSkeleton rows={3} label={t('account.devices.loading')} />}
        {isError && <LoadFailed onRetry={() => void refetch()} />}
        {!isLoading && !isError && devices.length === 0 && (
          <div className="flex flex-col items-center gap-3 py-8 text-center">
            <MonitorSmartphone className="size-8 text-muted-foreground/50" />
            <p className="text-sm text-muted-foreground">{t('account.devices.empty')}</p>
          </div>
        )}
        {!isLoading && devices.length > 0 && (
          <ul className="space-y-2">
            {devices.map((device: TrustedDevice) => (
              <DeviceRow
                key={device.uuid}
                device={device}
                onRevoke={(uuid) => void revoke(uuid)}
                revoking={revokeMutation.isPending}
              />
            ))}
          </ul>
        )}
      </SettingsCard>
    </AccountLayout>
  )
}
