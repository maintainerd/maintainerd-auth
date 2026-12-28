import { useState, useMemo } from "react"
import { useTranslation } from "react-i18next"
import { Monitor, Globe, Calendar, Clock, Trash2 } from "lucide-react"
import { formatDateTime } from "@/lib/format"
import { InformationCard } from "@/components/card"
import { EmptyState } from "@/components/details"
import { DataTablePagination, usePaginationTable, RowActions, type RowActionItem } from "@/components/data-table"
import { useUserSessions, useRevokeUserSession, useRevokeAllUserSessions } from "@/hooks/useUsers"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import type { UserSession } from "@/services/api/users/types"
import { type PaginationState } from "@tanstack/react-table"
import { ListSkeleton } from "@maintainerd/maintainerd-ui"

interface UserSessionsProps {
  userId: string
}

function formatDate(value?: string | null) {
  return formatDateTime(value, "dateTime")
}

export function UserSessions({ userId }: UserSessionsProps) {
  const { t } = useTranslation()
  const [pagination, setPagination] = useState<PaginationState>({ pageIndex: 0, pageSize: 10 })
  const { data, isLoading, isError } = useUserSessions(userId)
  const mayUpdate = useCan("user:update")
  const { showSuccess, showError } = useToast()
  const revokeMutation = useRevokeUserSession()
  const revokeAllMutation = useRevokeAllUserSessions()

  const sessions = useMemo(() => data ?? [], [data])

  const handleRevokeAll = async () => {
    try {
      await revokeAllMutation.mutateAsync(userId)
      showSuccess(t("users.sessions.allRevoked"))
    } catch (error) {
      showError(error)
    }
  }

  const revokeAllActions: RowActionItem[] = !mayUpdate ? [] : [
    {
      key: "revoke-all",
      label: t("users.sessions.revokeAll"),
      icon: Trash2,
      destructive: true,
      onSelect: handleRevokeAll,
      confirm: {
        title: t("users.sessions.revokeAllTitle"),
        description: t("users.sessions.revokeAllDescription"),
        confirmText: t("users.sessions.revokeAllConfirm"),
      },
    },
  ]

  const paginatedSessions = useMemo(() => {
    const start = pagination.pageIndex * pagination.pageSize
    return sessions.slice(start, start + pagination.pageSize)
  }, [sessions, pagination])

  const table = usePaginationTable({
    pagination,
    onPaginationChange: setPagination,
    pageCount: Math.max(1, Math.ceil(sessions.length / pagination.pageSize)),
  })

  const revokeSession = async (session: UserSession) => {
    try {
      await revokeMutation.mutateAsync({ userId, sessionId: session.session_id })
      showSuccess(t("users.sessions.revoked"))
    } catch (error) {
      showError(error)
    }
  }

  const sessionActions = (session: UserSession): RowActionItem[] => !mayUpdate ? [] : [
    {
      key: "revoke",
      label: t("users.sessions.revoke"),
      icon: Trash2,
      destructive: true,
      onSelect: () => revokeSession(session),
      confirm: {
        title: t("users.sessions.revoke"),
        description: t("users.sessions.revokeDescription"),
        confirmText: t("users.sessions.revokeConfirm"),
      },
    },
  ]

  return (
    <InformationCard
      title={t("users.sessions.title")}
      description={t("users.sessions.description")}
      icon={Monitor}
      action={sessions.length > 0 ? <RowActions items={revokeAllActions} variant="header" /> : undefined}
    >
      <div className="space-y-4">
        {isLoading && <ListSkeleton label={t("components.loadingScreen.loading")} />}

        {isError && <p className="py-8 text-center text-sm text-destructive">{t("users.sessions.loadFailed")}</p>}

        {data && data.length === 0 && (
          <EmptyState
            icon={Monitor}
            title={t("users.sessions.emptyTitle")}
            description={t("users.sessions.emptyDescription")}
          />
        )}

        {paginatedSessions.length > 0 && (
          <div className="space-y-3">
            {paginatedSessions.map((session) => (
              <div
                data-md-listing-item
                key={session.session_id}
                className="flex items-start justify-between gap-3 rounded-lg border p-4"
              >
                <div className="flex min-w-0 items-start gap-3">
                  <div data-md-listing-icon className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
                    <Monitor className="size-4" />
                  </div>
                  <div className="min-w-0 space-y-1">
                    <p className="break-words text-sm font-medium">{session.user_agent || t("users.sessions.unknownDevice")}</p>
                    <div data-md-listing-meta className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
                      {session.ip_address && (
                        <span className="inline-flex items-center gap-1 font-mono">
                          <Globe className="size-3" />
                          {session.ip_address}
                        </span>
                      )}
                      <span className="inline-flex items-center gap-1">
                        <Clock className="size-3" />
                        {t("users.sessions.lastUsed", { date: formatDate(session.last_used_at) })}
                      </span>
                      <span className="inline-flex items-center gap-1">
                        <Calendar className="size-3" />
                        {t("users.sessions.started", { date: formatDate(session.created_at) })}
                      </span>
                    </div>
                  </div>
                </div>
                <RowActions items={sessionActions(session)} />
              </div>
            ))}
          </div>
        )}

        {sessions.length > 0 && (
          <div className="border-t pt-4">
            <DataTablePagination table={table} rowCount={sessions.length} />
          </div>
        )}
      </div>
    </InformationCard>
  )
}
