import { useMemo, useState } from "react"
import { useTranslation } from "react-i18next"
import { Button } from "@maintainerd/maintainerd-ui"
import { groupPermissions } from "@/lib/permissionGroups"
import type { PermissionEntity } from "@/services/api/permissions/types"

/** Groups before "Show all": about one screen. */
const FIRST_GROUPS = 14
const CHIP = "rounded-md border bg-muted/40 px-2 py-0.5 text-left font-mono text-xs leading-relaxed [overflow-wrap:anywhere]"

/** The permissions of an API, together by what they are about (UIX-383). One of your own opens to edit. */
export function ApiPermissionGroups({ permissions, onEdit }: {
  permissions: readonly PermissionEntity[]
  onEdit?: (permission: PermissionEntity) => void
}) {
  const { t } = useTranslation()
  const [showsAll, setShowsAll] = useState(false)
  const groups = useMemo(() => groupPermissions(permissions), [permissions])
  const shown = showsAll ? groups : groups.slice(0, FIRST_GROUPS)

  return (
    <div className="-mx-6 -mb-6 border-t">
      <ul className="divide-y">
        {shown.map((group) => (
          <li key={group.resource} className="flex flex-col gap-2 px-6 py-3 sm:flex-row sm:items-start sm:gap-5">
            <p className="shrink-0 pt-0.5 text-sm font-medium sm:w-52">
              {group.title}
              {group.own && <span className="ml-2 text-xs font-normal text-muted-foreground">{t("apis.permissionsTab.ownAccount")}</span>}
            </p>
            <ul className="flex min-w-0 flex-1 flex-wrap gap-2">
              {group.items.map(({ permission }) => (
                <li key={permission.permission_id} className="min-w-0">
                  {onEdit && !permission.is_system ? (
                    <button
                      type="button"
                      title={permission.description}
                      aria-label={t("apis.permissionsTab.editNamed", { name: permission.name })}
                      onClick={() => onEdit(permission)}
                      className={`${CHIP} outline-none hover:border-primary focus-visible:ring-2 focus-visible:ring-ring`}
                    >
                      {permission.name}
                    </button>
                  ) : (
                    <span title={permission.description} className={`inline-block ${CHIP}`}>{permission.name}</span>
                  )}
                </li>
              ))}
            </ul>
          </li>
        ))}
      </ul>
      {shown.length < groups.length && (
        <div className="flex items-center justify-between gap-4 border-t px-6 py-3.5">
          <p className="text-sm text-muted-foreground">{t("apis.permissionsTab.showing", { shown: shown.length, total: groups.length })}</p>
          <Button variant="outline" size="sm" onClick={() => setShowsAll(true)}>{t("apis.permissionsTab.showAll")}</Button>
        </div>
      )}
    </div>
  )
}
