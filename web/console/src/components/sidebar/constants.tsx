import {
	Settings,
	Shield,
	Users,
	Webhook,
	LayoutDashboard,
	Palette,
	Server,
	KeyRound,
	Layers,
	TrendingUp,
	Mail,
	Building2,
} from "lucide-react"
import type { TFunction } from "i18next"
import type { SideNavSection } from "@maintainerd/maintainerd-ui"

export const data = {
  navSections: [
    {
      labelKey: "components.nav.sections.overview" as const,
      items: [
        {
          titleKey: "components.nav.items.dashboard" as const,
          href: "/dashboard",
          icon: LayoutDashboard,
        },
      ],
    },
    {
      labelKey: "components.nav.sections.identityAccess" as const,
      items: [
        {
          titleKey: "components.nav.items.userManagement" as const,
          href: "/user-management",
          icon: Users,
          alsoActiveOn: ["/users", "/roles", "/invites"],
        },
        {
          titleKey: "components.nav.items.authentication" as const,
          href: "/authentication",
          icon: KeyRound,
          alsoActiveOn: ["/providers/identity", "/registration-flows"],
        },
      ],
    },
    {
      labelKey: "components.nav.sections.applicationsApis" as const,
      items: [
        {
          titleKey: "components.nav.items.applications" as const,
          href: "/applications",
          icon: Layers,
          alsoActiveOn: ["/clients", "/workload-identity"],
        },
        {
          titleKey: "components.nav.items.apisResources" as const,
          href: "/apis-resources",
          icon: Server,
          alsoActiveOn: ["/services", "/apis", "/policies"],
        },
      ],
    },
    {
      labelKey: "components.nav.sections.security" as const,
      items: [
        {
          titleKey: "components.nav.items.security" as const,
          href: "/security",
          icon: Shield,
        },
      ],
    },
    {
      labelKey: "components.nav.sections.brandingMessaging" as const,
      items: [
        {
          titleKey: "components.nav.items.branding" as const,
          href: "/branding",
          icon: Palette,
        },
        {
          titleKey: "components.nav.items.messaging" as const,
          href: "/messaging",
          icon: Mail,
        },
      ],
    },
    {
      labelKey: "components.nav.sections.operations" as const,
      items: [
        {
          titleKey: "components.nav.items.eventsWebhooks" as const,
          href: "/events",
          icon: Webhook,
        },
        {
          titleKey: "components.nav.items.monitoring" as const,
          href: "/monitoring",
          icon: TrendingUp,
        },
      ],
    },
    {
      labelKey: "components.nav.sections.administration" as const,
      items: [
        {
          titleKey: "components.nav.items.tenants" as const,
          href: "/tenants",
          icon: Building2,
        },
        {
          titleKey: "components.nav.items.settings" as const,
          href: "/settings",
          icon: Settings,
        },
      ],
    },
  ],
}

/** The sections with their labels in the current language; constants keep keys. */
export function translateNavSections(sections: typeof data.navSections, t: TFunction): SideNavSection[] {
  return sections.map(({ labelKey, items }) => ({
    label: t(labelKey),
    items: items.map(({ titleKey, ...item }) => ({ ...item, title: t(titleKey) })),
  }))
}
