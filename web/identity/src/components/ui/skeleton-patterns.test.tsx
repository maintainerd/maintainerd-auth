import { describe, expect, it } from "vitest"
import { render, screen } from "@testing-library/react"
import { ListSkeleton } from "./skeleton-patterns"

describe("ListSkeleton (UIX-111)", () => {
  it("is the one list loading state and says what is loading to screen readers", () => {
    render(<ListSkeleton rows={2} label="Loading devices…" />)
    expect(screen.getByRole("status")).toHaveTextContent("Loading devices…")
  })
})
