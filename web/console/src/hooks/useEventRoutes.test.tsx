import { describe, it, expect, vi } from "vitest"
import type { ReactNode } from "react"
import { renderHook, waitFor } from "@testing-library/react"
import { QueryClientProvider } from "@tanstack/react-query"
import { createTestQueryClient } from "@/test/utils"
import { useEventRoutesList } from "./useEventRoutes"
import type { EventRoute } from "@/services/api/event-routes/types"

const route = (key: string, enabled: boolean, created: string): EventRoute => ({
  uuid: key, event_type_id: `t-${key}`, event_type_key: key, channel: "rabbitmq", enabled,
  created_at: created, updated_at: created,
})

vi.mock("@/services/api/event-routes", () => ({
  fetchEventRoutes: () => Promise.resolve([
    route("user_created", true, "2026-01-03"),
    route("user_deleted", false, "2026-01-01"),
    route("role_updated", true, "2026-01-02"),
  ]),
}))

function list(params: Record<string, unknown>) {
  const client = createTestQueryClient()
  const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>
  return renderHook(() => useEventRoutesList(params), { wrapper })
}

// The API returns the whole list, so the listing's search, filter, sort and
// paging run in the hook (D6).
describe("useEventRoutesList", () => {
  it("sorts and pages the routes", async () => {
    const { result } = list({ page: 1, limit: 2, sort_by: "created_at", sort_order: "asc" })
    await waitFor(() => expect(result.current.data).toBeDefined())
    expect(result.current.data?.total).toBe(3)
    expect(result.current.data?.rows.map((r) => r.event_type_key)).toEqual(["user_deleted", "role_updated"])
  })

  it("searches by event key and filters by status", async () => {
    const { result } = list({ page: 1, limit: 10, sort_by: "event_type_key", event_type_key: "USER", status: "enabled" })
    await waitFor(() => expect(result.current.data).toBeDefined())
    expect(result.current.data?.rows.map((r) => r.event_type_key)).toEqual(["user_created"])
    expect(result.current.data?.total).toBe(1)
  })
})
