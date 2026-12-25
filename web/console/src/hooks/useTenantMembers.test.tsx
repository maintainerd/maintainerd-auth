import { describe, it, expect, vi } from "vitest"
import type { ReactNode } from "react"
import { renderHook, waitFor } from "@testing-library/react"
import { QueryClientProvider } from "@tanstack/react-query"
import { createTestQueryClient, type TestSession } from "@/test/utils"
import { useMemberPermissions } from "./useTenantMembers"

const rows = (role: string, userId: string) => ({
  success: true,
  data: { rows: [{ tenant_member_id: `tm-${userId}`, role, user: { user_id: userId } }], total: 1, page: 1, limit: 10, total_pages: 1 },
})
vi.mock("@/services/api/tenants/members", () => ({
  fetchTenantMembers: (_t: string, p: { role?: string }) =>
    Promise.resolve(p.role === "owner" ? rows("owner", "u-owner") : rows("admin", "u-admin")),
}))

function perms(session: TestSession, tenantId = "t-1") {
  const client = createTestQueryClient(session)
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  )
  return renderHook(() => useMemberPermissions(tenantId), { wrapper }).result
}

describe("useMemberPermissions (UIX-008)", () => {
  it("the owner changes roles; no reason needed", async () => {
    const result = perms({ isRootTenant: false, userId: "u-owner" })
    await waitFor(() => expect(result.current.isOwner).toBe(true))
    expect(result.current).toMatchObject({ canChangeRoles: true, canManageMembers: true, canAssignOwner: false, reassignNeedsReason: false })
  })

  it("an admin manages members but not roles", async () => {
    const result = perms({ isRootTenant: false, userId: "u-admin" })
    await waitFor(() => expect(result.current.canManageMembers).toBe(true))
    expect(result.current.canChangeRoles).toBe(false)
  })

  it("a plain member manages nothing", () => {
    const result = perms({ isRootTenant: false, userId: "u-other" })
    expect(result.current).toMatchObject({ canManageMembers: false, canChangeRoles: false })
  })

  it("root IT may reassign the owner, with a reason", () => {
    const result = perms({ isRootTenant: true, userId: "u-root" })
    expect(result.current).toMatchObject({ rootIT: true, canChangeRoles: true, canAssignOwner: true, reassignNeedsReason: true })
  })
})

// UIX-257: on its own tenant even root IT is judged by membership (the server's
// authorizeTenantManagement); only another tenant goes through the cross-tenant rule.
describe("useMemberPermissions on the caller's own tenant (UIX-257)", () => {
  it("offers a super-admin who is not a member nothing to manage", () => {
    // The seeded current tenant is "t-test": this is the caller's own tenant.
    const result = perms({ isRootTenant: true, userId: "u-root" }, "t-test")
    expect(result.current).toMatchObject({
      rootIT: false,
      canManageMembers: false,
      canChangeRoles: false,
      canAssignOwner: false,
    })
  })

  it("still lets the owner of their own tenant manage it", async () => {
    const result = perms({ isRootTenant: true, userId: "u-owner" }, "t-test")
    await waitFor(() => expect(result.current.isOwner).toBe(true))
    expect(result.current).toMatchObject({ canManageMembers: true, canChangeRoles: true, canAssignOwner: false })
  })
})

// UIX-269: every write needs tenant:update as well as the role.
describe("useMemberPermissions for a read-only role (UIX-269)", () => {
  it("offers nothing to root IT or to an owner without tenant:update", async () => {
    const root = perms({ isRootTenant: true, userId: "u-root", permissions: ["tenant:read"] })
    expect(root.current).toMatchObject({ rootIT: true, canManageMembers: false, canChangeRoles: false, canAssignOwner: false })

    const owner = perms({ isRootTenant: false, userId: "u-owner", permissions: ["tenant:read"] })
    await waitFor(() => expect(owner.current.isOwner).toBe(true))
    expect(owner.current).toMatchObject({ canManageMembers: false, canChangeRoles: false })
  })
})
