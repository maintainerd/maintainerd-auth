import { expect, it, vi } from "vitest"
import { render, screen } from "@testing-library/react"
import { TabsList, TabsTrigger } from "@maintainerd/maintainerd-ui"
import { DetailTabs } from "./DetailTabs"

it("brings the open tab into view on a narrow window (UIX-340)", () => {
  vi.spyOn(HTMLElement.prototype, "scrollWidth", "get").mockReturnValue(900)
  vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(300)
  vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(function (this: HTMLElement) {
    return { left: this.textContent === "Last" ? 700 : 0 } as DOMRect
  })
  render(
    <DetailTabs value="b">
      <TabsList><TabsTrigger value="a">First</TabsTrigger><TabsTrigger value="b">Last</TabsTrigger></TabsList>
    </DetailTabs>,
  )
  expect(screen.getByRole("tablist").scrollLeft).toBeGreaterThan(0)
})
