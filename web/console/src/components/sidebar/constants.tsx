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
	type LucideIcon,
} from "lucide-react"
import type { ComponentType } from "react"
import type { TFunction } from "i18next"
import type { NavSection } from "./NavMain"

// Sidenav icons: lucide, wrapped so the active item renders a bolder stroke and
// inactive items a thinner one (mirroring the active/inactive weight used for the
// nav text). Icons inherit the nav item's text color.
const li =
	(IconCmp: LucideIcon): ComponentType<{ className?: string; active?: boolean }> =>
	({ className, active }) =>
		<IconCmp className={className} strokeWidth={active ? 2.25 : 1.5} />

export const data = {
  user: {
    name: "shadcn",
    email: "m@example.com",
    avatar: "/avatars/shadcn.jpg",
  },
  navSections: [
    {
      labelKey: "components.nav.sections.overview" as const,
      items: [
        {
          titleKey: "components.nav.items.dashboard" as const,
          route: "/dashboard",
          icon: li(LayoutDashboard),
        },
      ],
    },
    {
      labelKey: "components.nav.sections.identityAccess" as const,
      items: [
        {
          titleKey: "components.nav.items.userManagement" as const,
          route: "/user-management",
          icon: li(Users),
          activeRoutes: ["/users", "/roles", "/invites"],
        },
        {
          titleKey: "components.nav.items.authentication" as const,
          route: "/authentication",
          icon: li(KeyRound),
          activeRoutes: ["/providers/identity", "/registration-flows"],
        },
      ],
    },
    {
      labelKey: "components.nav.sections.applicationsApis" as const,
      items: [
        {
          titleKey: "components.nav.items.applications" as const,
          route: "/applications",
          icon: li(Layers),
          activeRoutes: ["/clients", "/workload-identity"],
        },
        {
          titleKey: "components.nav.items.apisResources" as const,
          route: "/apis-resources",
          icon: li(Server),
          activeRoutes: ["/services", "/apis", "/policies", "/permissions"],
        },
      ],
    },
    {
      labelKey: "components.nav.sections.security" as const,
      items: [
        {
          titleKey: "components.nav.items.security" as const,
          route: "/security",
          icon: li(Shield),
        },
      ],
    },
    {
      labelKey: "components.nav.sections.brandingMessaging" as const,
      items: [
        {
          titleKey: "components.nav.items.branding" as const,
          route: "/branding",
          icon: li(Palette),
        },
        {
          titleKey: "components.nav.items.messaging" as const,
          route: "/messaging",
          icon: li(Mail),
        },
      ],
    },
    {
      labelKey: "components.nav.sections.operations" as const,
      items: [
        {
          titleKey: "components.nav.items.eventsWebhooks" as const,
          route: "/events",
          icon: li(Webhook),
        },
        {
          titleKey: "components.nav.items.monitoring" as const,
          route: "/monitoring",
          icon: li(TrendingUp),
        },
      ],
    },
    {
      labelKey: "components.nav.sections.administration" as const,
      items: [
        {
          titleKey: "components.nav.items.tenants" as const,
          route: "/tenants",
          icon: li(Building2),
        },
        {
          titleKey: "components.nav.items.settings" as const,
          route: "/settings",
          icon: li(Settings),
        },
      ],
    },
  ],
}

/** The sections with their labels in the current language; constants keep keys. */
export function translateNavSections(sections: typeof data.navSections, t: TFunction): NavSection[] {
  return sections.map(({ labelKey, items }) => ({
    label: t(labelKey),
    items: items.map(({ titleKey, ...item }) => ({ ...item, title: t(titleKey) })),
  }))
}
