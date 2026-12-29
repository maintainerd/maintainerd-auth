import { useMemo, useState } from "react"
import { Check } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Button } from "@maintainerd/maintainerd-ui"
import { groupPermissions, readableName, type PermissionGroup } from "@/lib/permissionGroups"
import type { RolePermissionEntity } from "@/services/api/roles/types"

const COLUMNS = ["read", "create", "update", "delete"] as const
/** Rows before "Show all": about one screen. */
const FIRST_ROWS = 18

type Row = PermissionGroup<RolePermissionEntity>

/** What a role may do, one line for each kind of thing and a tick for each action (UIX-378). */
export function RolePermissionTable({ permissions }: { permissions: readonly RolePermissionEntity[] }) {
  const { t } = useTranslation()
  const [showsAll, setShowsAll] = useState(false)
  // Two APIs may both have "notes:read": one block for each API.
  const apis = useMemo(() => {
    const byApi = new Map<string, RolePermissionEntity[]>()
    for (const permission of permissions) {
      const name = permission.api?.display_name || permission.api?.name || ""
      byApi.set(name, [...(byApi.get(name) ?? []), permission])
    }
    return [...byApi].sort(([a], [b]) => a.localeCompare(b)).map(([name, items]) => ({ name, rows: groupPermissions(items) }))
  }, [permissions])
  const total = apis.reduce((sum, api) => sum + api.rows.length, 0)

  let left = showsAll ? total : FIRST_ROWS
  return (
    <div className="-mx-6 -mb-6 border-t">
      {apis.map((api) => {
        const rows = api.rows.slice(0, Math.max(left, 0))
        left -= api.rows.length
        return rows.length > 0 && <ApiTable key={api.name} name={api.name} rows={rows} />
      })}
      {!showsAll && total > FIRST_ROWS && (
        <div className="flex items-center justify-between gap-4 border-t px-6 py-3.5">
          <p className="text-sm text-muted-foreground">{t("roles.permissionsTab.showing", { shown: FIRST_ROWS, total })}</p>
          <Button variant="outline" size="sm" onClick={() => setShowsAll(true)}>{t("roles.permissionsTab.showAll")}</Button>
        </div>
      )}
    </div>
  )
}

function ApiTable({ name, rows }: { name: string; rows: Row[] }) {
  const { t } = useTranslation()
  return (
    <table className="w-full border-collapse text-sm not-first:border-t">
      <thead>
        <tr className="border-b bg-muted/40 text-[12.5px] text-muted-foreground *:py-2.5 *:font-medium">
          <th scope="col" className="pl-3.5 text-left sm:pl-6">{name}</th>
          {COLUMNS.map((action) => (
            <th key={action} scope="col" className="w-[11%] px-0.5 text-center">{t(`roles.permissionsTab.actions.${action}`)}</th>
          ))}
          <th scope="col" className="w-1/5 pr-2 text-left sm:pr-6">{t("roles.permissionsTab.actions.other")}</th>
        </tr>
      </thead>
      <tbody>
        {rows.map((row) => (
          <tr key={row.resource} className="h-11.5 border-b last:border-b-0">
            <th scope="row" className="pl-3.5 text-left font-medium sm:pl-6">
              {row.title}
              {row.own && <span className="ml-2 text-xs font-normal text-muted-foreground">{t("roles.permissionsTab.ownAccount")}</span>}
            </th>
            {COLUMNS.map((action) => {
              const item = row.items.find((entry) => entry.action === action)
              return (
                <td key={action} className="px-0.5 text-center">
                  {item ? (
                    <span
                      role="img"
                      aria-label={item.permission.name}
                      title={item.permission.name}
                      className="inline-flex size-6 items-center justify-center rounded-md bg-[var(--md-icon-container-bg,var(--tint))] text-[var(--md-icon-container-text,var(--tint-foreground))]"
                    >
                      <Check className="size-4" aria-hidden />
                    </span>
                  ) : (
                    <span className="inline-block h-0.5 w-2.5 rounded-full bg-border align-middle">
                      <span className="sr-only">{t("roles.permissionsTab.notAllowed")}</span>
                    </span>
                  )}
                </td>
              )
            })}
            <td className="py-1.5 pr-2 sm:pr-6">
              <span className="flex flex-wrap gap-1.5">
                {row.items.filter((entry) => !(COLUMNS as readonly string[]).includes(entry.action)).map((entry) => (
                  <span key={entry.permission.permission_id} title={entry.permission.name} className="rounded-md border bg-muted/40 px-2 py-0.5 text-[12.5px]">
                    {readableName(entry.action || entry.permission.name)}
                  </span>
                ))}
              </span>
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}
