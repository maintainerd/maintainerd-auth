import type { ComponentProps } from "react"
import { PageHead, type Fact } from "@maintainerd/maintainerd-ui"
import { EMPTY_VALUE } from "@/lib/format"

export type DetailFact = Fact

/** The top of a detail page (UIX-377). A fact that the console shows as "none" is left out. */
export function DetailHead({ attributes = [], ...props }: Omit<ComponentProps<typeof PageHead>, "facts"> & { attributes?: DetailFact[] }) {
  return <PageHead facts={attributes.filter(({ value }) => value !== EMPTY_VALUE)} {...props} />
}
