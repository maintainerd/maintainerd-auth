import { useState } from "react"
import { Clock, Mail, UserRound, type LucideIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { ChoiceCards, FieldError, InitialsAvatar, ListSkeleton, PickList, PickRow } from "@maintainerd/maintainerd-ui"
import { FormInputField } from "@/components/form"
import { FormEmailField } from "@/components/inputs/FormEmailField"
import { useMembershipCandidates } from "@/hooks/useUsers"
import type { FirstOwner } from "./firstOwner"

const KINDS: [FirstOwner["kind"], LucideIcon][] = [["invite", Mail], ["existing", UserRound], ["later", Clock]]

/** Who runs a new tenant: someone new by email, someone with an account, or nobody yet. */
export function FirstOwnerFields({ value, onChange, error, disabled }: {
  value: FirstOwner
  onChange: (value: FirstOwner) => void
  error?: string
  disabled: boolean
}) {
  const { t } = useTranslation()
  const [search, setSearch] = useState("")
  const isExisting = value.kind === "existing"
  const { data, isLoading } = useMembershipCandidates({ search: search || undefined, page: 1, limit: 100 }, { enabled: isExisting, ownUsers: false })

  return (
    <>
      <ChoiceCards
        name="first-owner"
        label={t("tenants.wizard.owner.kind")}
        value={value.kind}
        onChange={(kind) => onChange({ ...value, kind })}
        choices={KINDS.map(([kind, icon]) => ({ value: kind, icon, label: t(`tenants.wizard.owner.${kind}.label`), description: t(`tenants.wizard.owner.${kind}.description`) }))}
        disabled={disabled}
      />
      {value.kind === "invite" && (
        <FormEmailField
          id="first-owner-email"
          label={t("tenants.wizard.owner.email")}
          placeholder={t("tenants.wizard.owner.emailPlaceholder")}
          value={value.email}
          onChange={(event) => onChange({ ...value, email: event.target.value })}
          error={error}
          disabled={disabled}
          required
        />
      )}
      {isExisting && (
        <div className="space-y-3">
          <FormInputField id="first-owner-search" label={t("tenants.wizard.owner.search")} value={search} onChange={(event) => setSearch(event.target.value)} disabled={disabled} />
          {isLoading ? (
            <ListSkeleton rows={3} />
          ) : (
            <PickList role="group" aria-label={t("tenants.wizard.owner.people")} className="max-h-72">
              {(data?.rows ?? []).map((user) => (
                <PickRow
                  key={user.user_id}
                  selected={value.userId === user.user_id}
                  onToggle={() => onChange({ ...value, userId: value.userId === user.user_id ? "" : user.user_id })}
                  title={user.fullname || user.username}
                  description={user.email}
                  leading={<InitialsAvatar name={user.fullname || user.username} />}
                  disabled={disabled}
                />
              ))}
              {data?.rows.length === 0 && <p className="px-4 py-6 text-center text-sm text-muted-foreground">{t("tenants.members.add.noResults")}</p>}
            </PickList>
          )}
          {error && <FieldError>{error}</FieldError>}
        </div>
      )}
    </>
  )
}
