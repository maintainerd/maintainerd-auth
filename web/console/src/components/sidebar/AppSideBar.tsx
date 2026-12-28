import * as React from "react"
import { useTranslation } from "react-i18next"
import { NavMain } from "@/components/sidebar/NavMain"
import { Sidebar, SidebarContent } from "@maintainerd/maintainerd-ui"
import { data, translateNavSections } from "./constants"
import { useCanAccess } from "@/hooks/useAccess"

export function AppSidebar({ ...props }: React.ComponentProps<typeof Sidebar>) {
  // Only what the caller may open (UIX-009); empty sections drop out.
  const canAccess = useCanAccess()
  const { t } = useTranslation()
  const sections = React.useMemo(
    () =>
      translateNavSections(data.navSections, t)
        .map((section) => ({ ...section, items: section.items.filter((item) => canAccess(item.route)) }))
        .filter((section) => section.items.length > 0),
    [canAccess, t],
  )
  return (
    <Sidebar
      data-console-sidebar
      collapsible="offcanvas"
      {...props}
      className="!top-14 !h-[calc(100svh-3.5rem)] [&_[data-sidebar=sidebar]]:overflow-y-auto [&_[data-sidebar=sidebar]]:border-sidebar-border [&_[data-sidebar=sidebar]]:bg-sidebar [&_[data-sidebar=sidebar]]:text-sidebar-foreground"
    >
      <SidebarContent className="flex-none gap-1 overflow-visible bg-sidebar px-3 pb-4 pt-4">
        <nav aria-label={t("components.sidebar.navigation")}>
          <NavMain sections={sections} />
        </nav>
      </SidebarContent>
    </Sidebar>
  )
}
