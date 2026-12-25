import { describe, it, expect, vi, beforeEach } from "vitest"
import type { ReactNode } from "react"
import { renderHook, waitFor } from "@testing-library/react"
import { QueryClientProvider } from "@tanstack/react-query"
import { createTestQueryClient } from "@/test/utils"

const { getMock, updateTenantMock, updateStatusMock } = vi.hoisted(() => ({
  getMock: vi.fn(),
  updateTenantMock: vi.fn(),
  updateStatusMock: vi.fn(),
}))

vi.mock("@/services/api/client", () => ({ get: getMock }))
vi.mock("@/services/api/tenants", () => ({
  fetchTenantById: vi.fn(),
  createTenant: vi.fn(),
  updateTenant: updateTenantMock,
  updateTenantStatus: updateStatusMock,
  deleteTenant: vi.fn(),
}))

import { tenantKeys, useTenants, useUpdateTenant, useUpdateTenantStatus } from "./useTenants"

function setup() {
  const client = createTestQueryClient()
  const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>
  return { client, wrapper }
}

beforeEach(() => vi.clearAllMocks())

describe("useTenants", () => {
  it("sends the search term as one `search` parameter (UIX-262)", async () => {
    getMock.mockResolvedValue({ success: true, data: { rows: [], total: 0 } })
    const { wrapper } = setup()
    renderHook(() => useTenants({ search: "zebra", page: 1, limit: 10 }), { wrapper })

    await waitFor(() => expect(getMock).toHaveBeenCalled())
    const url = String(getMock.mock.calls[0][0])
    expect(new URL(url, "http://x").searchParams.get("search")).toBe("zebra")
    expect(url).not.toContain("display_name")
  })
})

// UIX-265: the details header reads the tenant's own query, so a change must refresh it.
describe("tenant mutations refresh the details query (UIX-265)", () => {
  it("a status change invalidates the tenant's detail and the lists", async () => {
    updateStatusMock.mockResolvedValue(undefined)
    const { client, wrapper } = setup()
    const invalidate = vi.spyOn(client, "invalidateQueries")
    const { result } = renderHook(() => useUpdateTenantStatus(), { wrapper })

    await result.current.mutateAsync({ tenantId: "t-9", status: "suspended" })

    expect(invalidate).toHaveBeenCalledWith({ queryKey: tenantKeys.detail("t-9") })
    expect(invalidate).toHaveBeenCalledWith({ queryKey: tenantKeys.lists() })
  })

  it("an edit invalidates the tenant's detail and the lists", async () => {
    updateTenantMock.mockResolvedValue(undefined)
    const { client, wrapper } = setup()
    const invalidate = vi.spyOn(client, "invalidateQueries")
    const { result } = renderHook(() => useUpdateTenant(), { wrapper })

    await result.current.mutateAsync({ tenantId: "t-9", data: { name: "a" } as never })

    expect(invalidate).toHaveBeenCalledWith({ queryKey: tenantKeys.detail("t-9") })
    expect(invalidate).toHaveBeenCalledWith({ queryKey: tenantKeys.lists() })
  })
})
