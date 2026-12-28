import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import type { ParseKeys } from "i18next"
import { useCanAccess } from "@/hooks/useAccess"
import type { LucideIcon } from "lucide-react"
import {
  AppWindow,
  Boxes,
  Building2,
  ChevronDown,
  ClipboardList,
  KeyRound,
  Mail,
  Palette,
  Plus,
  ScrollText,
  Server,
  Shield,
  User,
  Webhook,
} from "lucide-react"
import {
  Button,
  DropdownMenu,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@maintainerd/maintainerd-ui"
import { DropdownMenuContent } from "@/components/dropdown-menu"

type CreateItem = { labelKey: ParseKeys; route: string; icon: LucideIcon }
type CreateGroup = { labelKey: ParseKeys; items: CreateItem[] }

// Every "create" form across the app, grouped by feature area (mirrors the
// sidebar taxonomy). This is the single global entry point for creating anything.
const CREATE_GROUPS: CreateGroup[] = [
  {
    labelKey: "components.nav.sections.identityAccess",
    items: [
      { labelKey: "components.createMenu.items.user", route: "/users/create", icon: User },
      { labelKey: "components.createMenu.items.role", route: "/roles/create", icon: Shield },
      { labelKey: "components.createMenu.items.invitation", route: "/invites/create", icon: Mail },
      { labelKey: "components.createMenu.items.identityProvider", route: "/providers/identity/create", icon: KeyRound },
      { labelKey: "components.createMenu.items.registrationFlow", route: "/registration-flows/create", icon: ClipboardList },
    ],
  },
  {
    labelKey: "components.nav.sections.applicationsApis",
    items: [
      { labelKey: "components.createMenu.items.client", route: "/clients/create", icon: AppWindow },
      { labelKey: "components.createMenu.items.service", route: "/services/create", icon: Boxes },
      { labelKey: "components.createMenu.items.api", route: "/apis/create", icon: Server },
      { labelKey: "components.createMenu.items.policy", route: "/policies/create", icon: ScrollText },
    ],
  },
  {
    labelKey: "components.createMenu.groups.branding",
    items: [{ labelKey: "components.createMenu.items.theme", route: "/branding/templates/create", icon: Palette }],
  },
  {
    labelKey: "components.nav.sections.operations",
    items: [{ labelKey: "components.createMenu.items.webhook", route: "/webhooks/create", icon: Webhook }],
  },
  {
    labelKey: "components.nav.sections.administration",
    items: [{ labelKey: "components.createMenu.items.tenant", route: "/tenants/create", icon: Building2 }],
  },
]

export function CreateMenu() {
  const navigate = useNavigate()
  const { t } = useTranslation()
  const canAccess = useCanAccess()
  // Only the forms the caller may submit (UIX-009).
  const groups = CREATE_GROUPS
    .map((group) => ({ ...group, items: group.items.filter((item) => canAccess(item.route)) }))
    .filter((group) => group.items.length > 0)
  if (groups.length === 0) return null

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        {/* The menu trigger would replace the slot name the theme's Create button rule looks for. */}
        <Button data-slot="button" data-console-top-create-button>
          <Plus className="h-4 w-4" />
          <span className="sr-only sm:not-sr-only">{t("components.createMenu.create")}</span>
          <ChevronDown className="hidden h-4 w-4 opacity-80 sm:block" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="max-h-[75vh] w-56 overflow-y-auto">
        {groups.map((group, i) => (
          <div key={group.labelKey}>
            {i > 0 && <DropdownMenuSeparator />}
            <DropdownMenuLabel className="text-xs font-medium text-muted-foreground">
              {t(group.labelKey)}
            </DropdownMenuLabel>
            {group.items.map((item) => (
              <DropdownMenuItem
                key={item.route}
                className="cursor-pointer"
                onClick={() => navigate(item.route)}
              >
                <item.icon className="mr-2 h-4 w-4" />
                {t(item.labelKey)}
              </DropdownMenuItem>
            ))}
          </div>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
