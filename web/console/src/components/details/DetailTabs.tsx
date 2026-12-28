import * as React from "react"

import { cn, Tabs } from "@maintainerd/maintainerd-ui"

/**
 * Detail-page tabs: the generic `Tabs` primitive plus the shared detail-page
 * layout spacing — a gap above the tab bar (separating it from the header card)
 * and a comfortable gap between the bar and its content, so every detail page
 * lines up without repeating margins per page.
 *
 * The spacing lives here, not in the `ui/tabs` primitive, so that primitive
 * stays layout-neutral and reusable elsewhere (settings, config pages, etc.).
 *
 * On a narrow window the bar scrolls. The open tab is brought into view, or a
 * link to the last one shows a bar with none marked (UIX-340).
 */
export function DetailTabs({
  className,
  ...props
}: React.ComponentProps<typeof Tabs>) {
  const ref = React.useRef<HTMLDivElement>(null)
  React.useEffect(() => {
    const tab = ref.current?.querySelector<HTMLElement>('[role="tab"][data-state="active"]')
    const bar = tab?.closest<HTMLElement>('[role="tablist"]')
    if (!tab || !bar) return
    // Whichever of the two scrolls; the page itself must not move.
    for (const box of [bar, bar.parentElement]) {
      if (box && box.scrollWidth > box.clientWidth) box.scrollLeft += tab.getBoundingClientRect().left - box.getBoundingClientRect().left - (box.clientWidth - tab.offsetWidth) / 2
    }
  }, [props.value])
  return <Tabs ref={ref} className={cn("mt-2 gap-6", className)} {...props} />
}
