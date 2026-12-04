import { describe, it, expect, vi } from "vitest"
import type { ReactNode } from "react"
import { renderHook, waitFor } from "@testing-library/react"
import { Provider } from "react-redux"
import { QueryClientProvider } from "@tanstack/react-query"
import { createTestQueryClient, createTestStore } from "@/test/utils"
import { useMemberPermissions } from "./useTenantMembers"

const rows = (role: string, userId: string) => ({
  success: true,
  data: { rows: [{ tenant_member_id: `tm-${userId}`, role, user: { user_id: userId } }], total: 1, page: 1, limit: 10, total_pages: 1 },
})
vi.mock("@/services/api/tenants/members", () => ({
  fetchTenantMembers: (_t: string, p: { role?: string }) =>
    Promise.resolve(p.role === "owner" ? rows("owner", "u-owner") : rows("admin", "u-admin")),
}))

function perms(store: ReturnType<typeof createTestStore>) {
  const client = createTestQueryClient()
  const wrapper = ({ children }: { children: ReactNode }) => (
    <Provider store={store}>
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    </Provider>
  )
  return renderHook(() => useMemberPermissions("t-1"), { wrapper }).result
}

describe("useMemberPermissions (UIX-008)", () => {
  it("the owner changes roles; no reason needed", async () => {
    const result = perms(createTestStore({ isRootTenant: false, userId: "u-owner" }))
    await waitFor(() => expect(result.current.isOwner).toBe(true))
    expect(result.current).toMatchObject({ canChangeRoles: true, canManageMembers: true, canAssignOwner: false, reassignNeedsReason: false })
  })

  it("an admin manages members but not roles", async () => {
    const result = perms(createTestStore({ isRootTenant: false, userId: "u-admin" }))
    await waitFor(() => expect(result.current.canManageMembers).toBe(true))
    expect(result.current.canChangeRoles).toBe(false)
  })

  it("a plain member manages nothing", () => {
    const result = perms(createTestStore({ isRootTenant: false, userId: "u-other" }))
    expect(result.current).toMatchObject({ canManageMembers: false, canChangeRoles: false })
  })

  it("root IT may reassign the owner, with a reason", () => {
    const result = perms(createTestStore({ isRootTenant: true, userId: "u-root" }))
    expect(result.current).toMatchObject({ rootIT: true, canChangeRoles: true, canAssignOwner: true, reassignNeedsReason: true })
  })
})
