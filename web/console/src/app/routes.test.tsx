/**
 * UIX-011: the data router's error elements, on the real route table. A page
 * that crashes keeps the shell and recovers on retry or navigation; a chunk
 * gone after a deploy offers a reload; a crash while booting is the branded
 * full-page error, never a white screen.
 */
import { beforeEach, describe, expect, it, vi } from "vitest"
import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderApp } from "@/test/utils"
import { http, HttpResponse } from "msw"
import { server, setupMswServer } from "@/test/msw"

setupMswServer()

const crash = vi.hoisted(() => ({ dashboard: null as Error | null, outage: null as Error | null }))

vi.mock("@/components/navigation/FeatureSearch", () => ({ FeatureSearch: () => null }))
vi.mock("@/pages/dashboard", () => ({
  default: () => {
    if (crash.dashboard) throw crash.dashboard
    return <h1>Dashboard body</h1>
  },
}))
vi.mock("@/pages/monitoring/MonitoringPage", () => ({ default: () => <h1>Monitoring body</h1> }))
vi.mock("@/pages/service-unavailable/ServiceUnavailablePage", async (importOriginal) => {
  const Actual = (await importOriginal<typeof import("@/pages/service-unavailable/ServiceUnavailablePage")>()).default
  return {
    default: (props: Parameters<typeof Actual>[0]) => {
      if (crash.outage) throw crash.outage
      return <Actual {...props} />
    },
  }
})

beforeEach(() => {
  crash.dashboard = null
  crash.outage = null
  vi.spyOn(console, "error").mockImplementation(() => {})
})

describe("router error elements (UIX-011)", () => {
  it("a page that throws shows the error inside the shell, and Try again re-renders it", async () => {
    crash.dashboard = new Error("boom")
    const user = userEvent.setup()
    renderApp({ route: "/dashboard" })

    expect(await screen.findByRole("heading", { name: "Something went wrong" })).toBeInTheDocument()
    expect(screen.getByRole("link", { name: /user management/i })).toBeInTheDocument()

    crash.dashboard = null
    await user.click(screen.getByRole("button", { name: "Try again" }))
    expect(await screen.findByRole("heading", { name: "Dashboard body" })).toBeInTheDocument()
  })

  it("navigating away from a crashed page clears the error", async () => {
    crash.dashboard = new Error("boom")
    const { router } = renderApp({ route: "/dashboard" })
    expect(await screen.findByRole("heading", { name: "Something went wrong" })).toBeInTheDocument()

    await router.navigate("/monitoring")
    expect(await screen.findByRole("heading", { name: "Monitoring body" })).toBeInTheDocument()
    expect(screen.queryByRole("heading", { name: "Something went wrong" })).not.toBeInTheDocument()
  })

  it("a lazy page whose chunk is gone offers a reload, inside the shell", async () => {
    crash.dashboard = new TypeError("Failed to fetch dynamically imported module: /assets/dashboard.js")
    renderApp({ route: "/dashboard" })
    expect(await screen.findByRole("heading", { name: "A new version is available" })).toBeInTheDocument()
    expect(screen.getByRole("button", { name: "Reload page" })).toBeInTheDocument()
    expect(screen.getByRole("link", { name: /user management/i })).toBeInTheDocument()
  })

  it("a crash in the boot gate is the branded full-page error, not a white screen", async () => {
    crash.outage = new Error("boot broke")
    // An account the backend cannot answer for: boot renders the outage screen.
    renderApp({ route: "/dashboard" })
    // Registered after renderApp's handlers, so it answers first.
    server.use(http.get("*/api/v1/account", () => HttpResponse.json({ success: false }, { status: 503 })))

    expect(await screen.findByRole("heading", { name: "Something went wrong" })).toBeInTheDocument()
    expect(screen.getByRole("button", { name: "Reload page" })).toBeInTheDocument()
    expect(screen.queryByRole("link", { name: /user management/i })).not.toBeInTheDocument()
  })
})
