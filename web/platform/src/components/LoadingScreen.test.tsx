import { describe, expect, it } from "vitest"
import { render, screen, waitFor } from "@testing-library/react"
import { LoadingScreen } from "./LoadingScreen"

describe("LoadingScreen (UIX-332)", () => {
  it("shows the splash of index.html while mounted and names the wait for screen readers", async () => {
    const splash = document.createElement("div")
    splash.setAttribute("hidden", "")
    splash.id = "splash"
    document.body.append(splash)
    const { unmount } = render(<LoadingScreen message="Loading…" />)
    expect(screen.getByRole("status")).toHaveTextContent("Loading…")
    expect(splash).toBeVisible()
    unmount()
    await waitFor(() => expect(splash).not.toBeVisible())
    splash.remove()
  })
})
