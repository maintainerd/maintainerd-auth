import { useTranslation } from "react-i18next"
import { isEmpty, readableValue, type FieldChange } from "./readChanges"

/** What changed, before and after, one line for each field. */
export function ChangesTable({ fields, emptyCount }: { fields: FieldChange[]; emptyCount: number }) {
  const { t } = useTranslation()

  const show = (key: string, value: unknown): string => {
    if (isEmpty(value)) return t("auditLog.changes.empty")
    if (typeof value === "boolean") return value ? t("auditLog.changes.yes") : t("auditLog.changes.no")
    if (Array.isArray(value) && value.every((item) => typeof item !== "object")) return value.join(", ")
    return typeof value === "object" ? JSON.stringify(value) : readableValue(key, String(value))
  }

  return (
    <div className="border-t">
      <table className="w-full table-fixed border-collapse text-sm [overflow-wrap:anywhere]">
        <thead>
          <tr className="border-b bg-muted/40 text-left text-[12.5px] text-muted-foreground *:px-2 *:py-2.5 *:font-medium *:first:pl-6 *:last:pr-6">
            <th scope="col" className="w-[28%]">{t("auditLog.changes.field")}</th>
            <th scope="col">{t("auditLog.changes.before")}</th>
            <th scope="col">{t("auditLog.changes.after")}</th>
          </tr>
        </thead>
        <tbody>
          {fields.map((field) => (
            <tr key={field.key} className="h-11.5 border-b last:border-b-0 *:px-2 *:py-2 *:first:pl-6 *:last:pr-6">
              <th scope="row" className="text-left font-normal text-muted-foreground">{field.label}</th>
              <td className={isEmpty(field.before) ? "text-muted-foreground" : undefined}>{show(field.key, field.before)}</td>
              <td>
                {field.isSame ? (
                  <span className="text-muted-foreground">{t("auditLog.changes.same")}</span>
                ) : (
                  <span className="rounded-[5px] bg-[var(--md-icon-container-bg,var(--tint))] box-decoration-clone px-2 py-0.5 font-medium text-[var(--md-icon-container-text,var(--tint-foreground))]">
                    {show(field.key, field.after)}
                  </span>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {emptyCount > 0 && (
        <p className="border-t px-6 py-3.5 text-sm text-muted-foreground">{t("auditLog.changes.moreEmpty", { count: emptyCount })}</p>
      )}
    </div>
  )
}
