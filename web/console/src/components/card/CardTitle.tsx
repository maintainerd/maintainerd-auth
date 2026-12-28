import type { ComponentProps } from "react"
import { CardTitle as BaseCardTitle } from "@maintainerd/maintainerd-ui"

/**
 * A card's title as a real heading under the page's own, so a screen reader can
 * list and jump between the sections of a page. The kit's is a plain div (UIX-343).
 */
export function CardTitle(props: ComponentProps<typeof BaseCardTitle>) {
  return <BaseCardTitle role="heading" aria-level={2} {...props} />
}
