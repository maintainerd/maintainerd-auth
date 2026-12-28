import { useMemo } from "react"
import { useTranslation } from "react-i18next"
import { MonitorSmartphone, Globe, MapPin, Calendar, Clock, ShieldCheck, Trash2 } from "lucide-react"
import { formatDateTime } from "@/lib/format"
import { InformationCard } from "@/components/card"
import { EmptyState } from "@/components/details"
import { RowActions, type RowActionItem } from "@/components/data-table"
import { useUserTrustedDevices, useRevokeUserDevice } from "@/hooks/useUsers"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import { formatUserAgent } from "@maintainerd/auth-platform/lib/userAgent"
import type { TrustedDevice } from "@/services/api/users/types"
import { ListSkeleton } from "@maintainerd/maintainerd-ui"

interface UserTrustedDevicesProps {
  userId: string
}

function formatDate(value?: string | null) {
  return formatDateTime(value, "dateTime")
}

export function UserTrustedDevices({ userId }: UserTrustedDevicesProps) {
  const { t } = useTranslation()
  const { data, isLoading, isError } = useUserTrustedDevices(userId)
  const devices = useMemo(() => data ?? [], [data])
  const mayUpdate = useCan("user:update")
  const { showSuccess, showError } = useToast()
  const revokeMutation = useRevokeUserDevice()

  const revokeDevice = async (device: TrustedDevice) => {
    try {
      await revokeMutation.mutateAsync({ userId, deviceId: device.uuid })
      showSuccess(t("users.devices.revoked"))
    } catch (e) {
      showError(e)
    }
  }

  const deviceActions = (device: TrustedDevice): RowActionItem[] => !mayUpdate ? [] : [
    {
      key: "revoke",
      label: t("users.devices.revoke"),
      icon: Trash2,
      destructive: true,
      onSelect: () => revokeDevice(device),
      confirm: {
        title: t("users.devices.revokeTitle"),
        description: t("users.devices.revokeDescription"),
        confirmText: t("users.devices.revokeConfirm"),
      },
    },
  ]

  return (
    <InformationCard
      title={t("users.devices.title")}
      description={t("users.devices.description")}
      icon={MonitorSmartphone}
    >
      <div className="space-y-4">
        {isLoading && <ListSkeleton label={t("components.loadingScreen.loading")} />}

        {isError && <p className="py-8 text-center text-sm text-destructive">{t("users.devices.loadFailed")}</p>}

        {data && data.length === 0 && (
          <EmptyState
            icon={MonitorSmartphone}
            title={t("users.devices.emptyTitle")}
            description={t("users.devices.emptyDescription")}
          />
        )}

        {devices.length > 0 && (
          <div className="space-y-3">
            {devices.map((device) => (
              <div
                data-md-listing-item
                key={device.uuid}
                className="flex items-start justify-between gap-3 rounded-lg border p-4"
              >
                <div className="flex min-w-0 items-start gap-3">
                  <div data-md-listing-icon className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
                    <MonitorSmartphone className="size-4" />
                  </div>
                  <div className="min-w-0 space-y-1">
                    <p className="break-words text-sm font-medium" title={device.user_agent || undefined}>
                      {device.device_name || formatUserAgent(device.user_agent)}
                    </p>
                    <div data-md-listing-meta className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
                      {device.location && (
                        <span className="inline-flex items-center gap-1">
                          <MapPin className="size-3" />
                          {device.location}
                        </span>
                      )}
                      {device.ip_address && (
                        <span className="inline-flex items-center gap-1 font-mono">
                          <Globe className="size-3" />
                          {device.ip_address}
                        </span>
                      )}
                      <span className="inline-flex items-center gap-1">
                        <Clock className="size-3" />
                        {t("users.devices.lastSeen", { date: formatDate(device.last_seen_at) })}
                      </span>
                      <span className="inline-flex items-center gap-1">
                        <Calendar className="size-3" />
                        {t("users.devices.trusted", { date: formatDate(device.created_at) })}
                      </span>
                      {device.trusted_until && (
                        <span className="inline-flex items-center gap-1">
                          <ShieldCheck className="size-3" />
                          {t("users.devices.expires", { date: formatDate(device.trusted_until) })}
                        </span>
                      )}
                    </div>
                  </div>
                </div>
                <RowActions items={deviceActions(device)} />
              </div>
            ))}
          </div>
        )}
      </div>
    </InformationCard>
  )
}
