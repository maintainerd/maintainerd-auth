import { useMemo } from "react"
import { useTranslation } from "react-i18next"
import { Link, useLocation } from "react-router-dom"
import {
  NavigationProvider,
  SideNav,
  SidePanelNav,
  type LinkComponent,
} from "@maintainerd/maintainerd-ui"
import { useCanAccess } from "@/hooks/useAccess"
import { data, translateNavSections } from "./constants"

const RouterLink: LinkComponent = ({ href, ...props }) => <Link to={href} {...props} />

/** Active on the page and on the pages under it; an item for one tab of a page only on that tab. */
function isActive(href: string, activePath = ""): boolean {
  if (href.includes("?")) return activePath === href
  const [pathname] = activePath.split("?")
  return pathname === href || pathname.startsWith(`${href}/`)
}

export function AppSidebar() {
  // Only what the caller may open (UIX-009); empty sections drop out.
  const canAccess = useCanAccess()
  const { t } = useTranslation()
  const { pathname, search } = useLocation()
  const sections = useMemo(
    () =>
      translateNavSections(data.navSections, t)
        .map((section) => ({ ...section, items: section.items.filter((item) => canAccess(item.href)) }))
        .filter((section) => section.items.length > 0),
    [canAccess, t],
  )
  return (
    <NavigationProvider LinkComponent={RouterLink} activePath={pathname + search} isActive={isActive}>
      <SidePanelNav>
        <SideNav sections={sections} label={t("components.sidebar.navigation")} />
      </SidePanelNav>
    </NavigationProvider>
  )
}
