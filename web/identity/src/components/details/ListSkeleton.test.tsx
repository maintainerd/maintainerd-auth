import { describe, expect, it } from "vitest"
import { render, screen } from "@testing-library/react"
import { ListSkeleton } from "./ListSkeleton"

describe("ListSkeleton (UIX-111)", () => {
  it("says what is loading to screen readers", () => {
    render(<ListSkeleton rows={2} label="Loading devices…" />)
    expect(screen.getByRole("status")).toHaveTextContent("Loading devices…")
  })
})
