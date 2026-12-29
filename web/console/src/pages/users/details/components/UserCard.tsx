import type { CSSProperties, ReactNode } from "react"
import { Building2, CalendarDays, CheckCircle2, CircleCheck, Clock, Mail, Minus, Phone, Shield, type LucideIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { cn, initials } from "@maintainerd/maintainerd-ui"
import { savedThemeFromMetadata } from "@maintainerd/auth-platform/theme/theme"
import { STATUS_DOT, isKnownStatus } from "@/components/badges/status"
import { useStatusLabel } from "@/components/badges"
import { useUserRoles } from "@/hooks/useUsers"
import { EMPTY_VALUE, formatDateTime, formatRelative } from "@/lib/format"
import { useTenant } from "@/hooks/useTenant"
import { brandImage, resolveBrandingLogoUrl } from "@/utils/branding"
import { useUserName } from "./useUserName"
import type { User } from "@/services/api/users/types"

function Fact({ icon: Icon, label, wide, children }: { icon: LucideIcon; label: string; wide?: boolean; children: ReactNode }) {
  return (
    <div className={cn("min-w-0", wide && "col-span-2")}>
      <dt className="flex items-center gap-1.5 text-xs text-[#a9b6cc]">
        <Icon className="size-3.5" aria-hidden />
        {label}
      </dt>
      <dd className="mt-0.5 text-sm font-medium [overflow-wrap:anywhere]">{children}</dd>
    </div>
  )
}

function Verified({ verified }: { verified: boolean }) {
  const { t } = useTranslation()
  return (
    <span className={cn("ml-2 inline-flex items-center gap-1 whitespace-nowrap text-xs", verified ? "text-[#6ee7b7]" : "text-[#a9b6cc]")}>
      {verified ? <CheckCircle2 className="size-3.5" aria-hidden /> : <Minus className="size-3.5" aria-hidden />}
      {t(verified ? "users.header.verified" : "users.header.notVerified")}
    </span>
  )
}

/**
 * The colours of the card. It is dark in both modes, like the top bar, so they
 * do not follow the mode; with a main colour of its own, they follow that.
 */
const OUR_COLORS = { "--card-ink": "#0f172a", "--card-band": "#13214a", "--card-face": "#dbe6fe", "--card-initials": "#17398f" }
const OWN_COLORS = {
  "--card-ink": "color-mix(in srgb, var(--primary) 22%, #0b1220)",
  "--card-band": "color-mix(in srgb, var(--primary) 55%, #0b1220)",
  "--card-face": "color-mix(in srgb, var(--primary) 14%, white)",
  "--card-initials": "color-mix(in srgb, var(--primary) 70%, black)",
}

/** The picture until an organization sets its own (Branding, Images). */
function CardShield() {
  return (
    <svg viewBox="0 0 24 24" className="absolute right-0 top-0.5 size-50">
      <path d="M12 2.5L4 5.5V12C4 16.5 8 20.5 12 21.5Z" fill="#1E40AF" />
      <path d="M12 2.5L20 5.5V12C20 16.5 16 20.5 12 21.5Z" fill="#2563EB" />
    </svg>
  )
}

/** Who this is, beside every tab of the user page (UIX-378). */
export function UserCard({ user, userId }: { user: User; userId: string }) {
  const { t } = useTranslation()
  const statusLabel = useStatusLabel()
  const { data: roles } = useUserRoles(userId, { page: 1, limit: 10 })
  const status = user.status.toLowerCase()
  const { full: name } = useUserName(user, userId)
  const branding = useTenant().currentTenant?.branding
  const picture = resolveBrandingLogoUrl(brandImage(branding, "user_card_image_url"))
  const hasOwnColor = Boolean(savedThemeFromMetadata(branding?.metadata).colors?.primary)

  return (
    <section aria-label={t("users.header.cardLabel")} style={(hasOwnColor ? OWN_COLORS : OUR_COLORS) as CSSProperties} className="w-full overflow-hidden rounded-lg bg-(--card-ink) text-white lg:sticky lg:top-4">
      <div className="relative h-26 overflow-hidden bg-(--card-band)" aria-hidden>
        {picture ? <img src={picture} alt="" className="size-full object-cover" /> : !branding?.logo_url && <CardShield />}
      </div>
      <div className="relative px-6 pb-6">
        <div aria-hidden className="-mt-10 flex size-20 items-center justify-center rounded-full border-4 border-(--card-ink) bg-(--card-face) text-[26px] font-semibold text-(--card-initials)">
          {initials(name)}
        </div>
        <h1 className="mt-3.5 text-[22px] font-semibold leading-tight tracking-tight [overflow-wrap:anywhere]">{name}</h1>
        <p className="text-sm text-[#c3cde0] [overflow-wrap:anywhere]">@{user.username}</p>
        <dl className="mt-5 grid grid-cols-2 gap-4">
          <Fact icon={CircleCheck} label={t("users.columns.status")}>
            <span className="inline-flex items-center gap-2">
              <span className={cn("size-2 rounded-full", (isKnownStatus(status) && STATUS_DOT[status]) || "bg-[#a9b6cc]")} aria-hidden />
              {statusLabel(user.status)}
            </span>
          </Fact>
          <Fact icon={Shield} label={t("users.header.role")}>
            {roles?.rows.length ? (
              <>
                {roles.rows[0].name}
                {roles.total > 1 && <span className="ml-1.5 whitespace-nowrap text-xs font-normal text-[#a9b6cc]">{t("users.header.moreRoles", { count: roles.total - 1 })}</span>}
              </>
            ) : EMPTY_VALUE}
          </Fact>
          <Fact icon={Mail} label={t("users.header.email")} wide>
            {user.email}
            <Verified verified={user.is_email_verified} />
          </Fact>
          <Fact icon={Phone} label={t("users.header.phone")} wide={Boolean(user.phone)}>
            {user.phone ? (
              <>
                {user.phone}
                <Verified verified={user.is_phone_verified} />
              </>
            ) : EMPTY_VALUE}
          </Fact>
          <Fact icon={Clock} label={t("users.header.lastSignIn")}>
            {user.last_login_at ? (
              <time dateTime={user.last_login_at} title={formatDateTime(user.last_login_at, "dateTime")}>{formatRelative(new Date(user.last_login_at))}</time>
            ) : EMPTY_VALUE}
          </Fact>
          {user.tenant && (
            <Fact icon={Building2} label={t("users.header.tenant")} wide>
              <span>{user.tenant.display_name}</span>
              <span className="ml-2 font-mono text-xs font-normal text-[#a9b6cc]">{user.tenant.name}</span>
            </Fact>
          )}
          <Fact icon={CalendarDays} label={t("users.header.created")}>{formatDateTime(user.created_at, "date")}</Fact>
          <Fact icon={CalendarDays} label={t("users.header.lastUpdated")}>{formatDateTime(user.updated_at, "date")}</Fact>
        </dl>
      </div>
    </section>
  )
}
