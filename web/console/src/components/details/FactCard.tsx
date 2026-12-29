import type { ReactNode } from "react"
import { Card, CardContent, FactList } from "@maintainerd/maintainerd-ui"
import { EMPTY_VALUE } from "@/lib/format"
import type { DetailFact } from "./DetailHead"

/** Facts under each other, for a page that has nothing else to show. One without a value is left out. */
export function FactCard({ facts, footer }: { facts: readonly DetailFact[]; footer?: ReactNode }) {
  return (
    <Card>
      <CardContent className="-my-2">
        <FactList facts={facts.filter(({ value }) => value !== EMPTY_VALUE)} />
        {footer}
      </CardContent>
    </Card>
  )
}
