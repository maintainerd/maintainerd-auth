import { describe, it, expect } from "vitest"
import { render, renderHook, screen } from "@testing-library/react"
import { StatusBadge } from "./StatusBadge"
import { useStatusLabel } from "@/components/badges"

describe("StatusBadge", () => {
  // Each case maps a status to the dot colour class it should resolve to.
  const cases: { status: string; dot: string }[] = [
    { status: "active", dot: "bg-success" },
    { status: "pending", dot: "bg-warning" },
    { status: "inactive", dot: "bg-muted-foreground" },
    { status: "suspended", dot: "bg-destructive" },
  ]

  for (const { status, dot } of cases) {
    it(`renders the "${status}" label with the ${dot} dot`, () => {
      const { container } = render(<StatusBadge status={status} />)
      // The text node is the catalog copy, not the API enum (UIX-218).
      const label = status[0].toUpperCase() + status.slice(1)
      expect(screen.getByText(label).textContent).toBe(label)
      expect(screen.queryByText(status, { exact: true })).not.toBeInTheDocument()
      // The dot is the first child span carrying the colour class.
      expect(container.querySelector(`.${dot}`)).toBeInTheDocument()
    })
  }

  it("prints every known keyword from the catalog", () => {
    render(<StatusBadge status="quarantined" />)
    expect(screen.getByText("Quarantined")).toBeInTheDocument()
  })

  it("prints an explicit label as given and an unknown keyword as the API sent it", () => {
    render(<><StatusBadge status="active" label="Live" /><StatusBadge status="weird" /></>)
    expect(screen.getByText("Live")).toBeInTheDocument()
    expect(screen.getByText("weird")).toBeInTheDocument()
  })

  it("falls back to the neutral dot for an unknown status", () => {
    const { container } = render(<StatusBadge status="mystery" />)
    expect(screen.getByText("mystery")).toBeInTheDocument()
    expect(container.querySelector(".bg-muted-foreground")).toBeInTheDocument()
  })

  it("matches statuses case-insensitively and merges a custom className", () => {
    const { container } = render(<StatusBadge status="ACTIVE" className="custom-class" />)
    expect(container.querySelector(".bg-success")).toBeInTheDocument()
    expect(screen.getByText("Active")).toHaveClass("custom-class")
  })

  // The Users filter groups list the label function in their memo deps; a new
  // function per render rebuilt them and re-ran the table's URL sync.
  it("keeps the same label function across renders", () => {
    const { result, rerender } = renderHook(() => useStatusLabel())
    const first = result.current
    rerender()
    expect(result.current).toBe(first)
  })
})
