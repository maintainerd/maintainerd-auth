import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"

import { renderWithProviders } from "@/test/utils"
import { MembersSettings } from "./MembersSettings"
import type { TenantMember } from "@/services/api/tenants/members"

const { useTenantMembersMock, memberPermsMock, deleteMutateAsync, showSuccessMock, showErrorMock } = vi.hoisted(() => ({
  useTenantMembersMock: vi.fn(),
  memberPermsMock: vi.fn(),
  deleteMutateAsync: vi.fn(),
  showSuccessMock: vi.fn(),
  showErrorMock: vi.fn(),
}))

vi.mock("@/hooks/useTenantMembers", () => ({
  useTenantMembers: (...args: unknown[]) => useTenantMembersMock(...args),
  useDeleteTenantMember: () => ({ mutateAsync: deleteMutateAsync, isPending: false }),
  useAddTenantMember: () => ({ mutateAsync: vi.fn(), isPending: false }),
  useTransferTenantOwnership: () => ({ mutateAsync: vi.fn(), isPending: false }),
  useUpdateTenantMemberRole: () => ({ mutateAsync: vi.fn(), isPending: false }),
  useInviteTenantMember: () => ({ mutateAsync: vi.fn(), isPending: false }),
  useMemberPermissions: () => memberPermsMock(),
}))

vi.mock("@/hooks/useUsers", () => ({
  useUsers: () => ({ data: { rows: [] }, isLoading: false }),
  // AddMemberDialog now sources its picker from the membership-candidates
  // endpoint, since those are the only users the backend will accept.
  useMembershipCandidates: () => ({ data: { rows: [] }, isLoading: false }),
}))

vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showSuccess: showSuccessMock, showError: showErrorMock }),
}))

vi.mock("@/hooks/useTenant", () => ({ useTenant: () => ({ currentTenant: null }) }))

function makeMember(n: number): TenantMember {
  return {
    tenant_member_id: `tm_${n}`,
    role: "member",
    created_at: "2025-01-01T00:00:00.000Z",
    updated_at: "2025-01-01T00:00:00.000Z",
    user: {
      user_id: `u_${n}`,
      username: `user${n}`,
      fullname: `Member ${n}`,
      email: `member${n}@example.com`,
      phone: "",
      is_email_verified: true,
      is_phone_verified: false,
      status: "active",
      metadata: {},
      created_at: "2025-01-01T00:00:00.000Z",
      updated_at: "2025-01-01T00:00:00.000Z",
    },
  }
}

/** One page of 10 rows out of a 25-member tenant — the shape that broke. */
function pageOfTwentyFive() {
  return {
    data: {
      data: {
        rows: Array.from({ length: 10 }, (_, i) => makeMember(i + 1)),
        total: 25,
        page: 1,
        limit: 10,
        total_pages: 3,
      },
    },
    isLoading: false,
    error: null,
  }
}

const OWNER_PERMS = { rootIT: false, isOwner: true, canManageMembers: true, canChangeRoles: true, canAssignOwner: false, reassignNeedsReason: false }
const MEMBER_PERMS = { rootIT: false, isOwner: false, canManageMembers: false, canChangeRoles: false, canAssignOwner: false, reassignNeedsReason: false }

beforeEach(() => {
  vi.clearAllMocks()
  useTenantMembersMock.mockReturnValue(pageOfTwentyFive())
  memberPermsMock.mockReturnValue(OWNER_PERMS)
})

describe("MembersSettings pagination", () => {
  // pageCount was derived from the current page's row count, so a full page of
  // 10 always computed to exactly 1 page and members 11+ were unreachable.
  it("reports the server's total, not the current page's row count", () => {
    renderWithProviders(<MembersSettings tenantId="t-1" />)

    expect(screen.getByText(/1-10 of 25 results/)).toBeInTheDocument()
  })

  it("enables next-page navigation when the server reports more pages", () => {
    renderWithProviders(<MembersSettings tenantId="t-1" />)

    expect(screen.getByRole("button", { name: "Go to next page" })).toBeEnabled()
    expect(screen.getByRole("button", { name: "Go to last page" })).toBeEnabled()
  })

  it("requests the next page from the server when paging forward", async () => {
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<MembersSettings tenantId="t-1" />)

    await user.click(screen.getByRole("button", { name: "Go to next page" }))

    // Not toHaveBeenLastCalledWith: the nested AddMemberDialog calls the same
    // hook with its own params, so the listing's call is not necessarily last.
    expect(useTenantMembersMock).toHaveBeenCalledWith("t-1", expect.objectContaining({ page: 2 }))
  })

  it("does not offer a next page when the server reports a single page", () => {
    useTenantMembersMock.mockReturnValue({
      data: { data: { rows: [makeMember(1)], total: 1, page: 1, limit: 10, total_pages: 1 } },
      isLoading: false,
      error: null,
    })

    renderWithProviders(<MembersSettings tenantId="t-1" />)

    expect(screen.getByText("1 result")).toBeInTheDocument()
    expect(screen.queryByRole("button", { name: "Go to next page" })).not.toBeInTheDocument()
  })
})

// UIX-008: the console mirrors the backend's owner/member rules.
describe("MembersSettings owner and member rules", () => {
  function withOwner() {
    const owner = { ...makeMember(1), role: "owner" as const }
    useTenantMembersMock.mockReturnValue({
      data: { data: { rows: [owner, makeMember(2)], total: 2, page: 1, limit: 10, total_pages: 1 } },
      isLoading: false,
      error: null,
    })
  }
  async function openMenus() {
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    const items: string[] = []
    for (const trigger of screen.queryAllByRole("button", { name: "Open menu" })) {
      await user.click(trigger)
      items.push(...screen.getAllByRole("menuitem").map((m) => m.textContent ?? ""))
      await user.keyboard("{Escape}")
    }
    return items
  }

  it("a plain member sees no add, invite, role, transfer or remove actions", async () => {
    memberPermsMock.mockReturnValue(MEMBER_PERMS)
    withOwner()
    renderWithProviders(<MembersSettings tenantId="t-1" />)
    expect(screen.queryByRole("button", { name: /add member/i })).not.toBeInTheDocument()
    expect(screen.queryByRole("button", { name: /invite/i })).not.toBeInTheDocument()
    expect(await openMenus()).toEqual([])
  })

  it("the owner can change roles, transfer ownership and remove members", async () => {
    withOwner()
    renderWithProviders(<MembersSettings tenantId="t-1" />)
    expect(screen.getByRole("button", { name: /add member/i })).toBeInTheDocument()
    const items = await openMenus()
    expect(items.some((t) => /transfer ownership/i.test(t))).toBe(true)
    expect(items.some((t) => /update role/i.test(t))).toBe(true)
    expect(items.some((t) => /remove member/i.test(t))).toBe(true)
  })

  it("the root tenant's owner cannot be transferred", async () => {
    withOwner()
    renderWithProviders(<MembersSettings tenantId="t-1" isSystemTenant />)
    expect((await openMenus()).some((t) => /transfer ownership/i.test(t))).toBe(false)
  })
})

// UIX-257: a caller who is not a member is refused the list (403); the card says
// why, and offers nothing the server would refuse.
describe("MembersSettings when the list is refused (UIX-257)", () => {
  it("explains that the caller is not a member, with no empty-list copy and no write controls", () => {
    useTenantMembersMock.mockReturnValue({ data: undefined, isLoading: false, error: Object.assign(new Error("forbidden"), { status: 403 }) })
    memberPermsMock.mockReturnValue(MEMBER_PERMS)

    renderWithProviders(<MembersSettings tenantId="t-1" />)

    expect(screen.getByText("You are not a member of this tenant")).toBeInTheDocument()
    expect(screen.queryByText("No members yet")).not.toBeInTheDocument()
    expect(screen.queryByText("Failed to load members")).not.toBeInTheDocument()
    expect(screen.queryByRole("button", { name: "Invite" })).not.toBeInTheDocument()
    expect(screen.queryByRole("button", { name: "Add Member" })).not.toBeInTheDocument()
  })

  it("keeps the generic message for any other failure", () => {
    useTenantMembersMock.mockReturnValue({ data: undefined, isLoading: false, error: Object.assign(new Error("boom"), { status: 500 }) })
    memberPermsMock.mockReturnValue(MEMBER_PERMS)

    renderWithProviders(<MembersSettings tenantId="t-1" />)

    expect(screen.getByText("Failed to load members")).toBeInTheDocument()
    expect(screen.queryByText("You are not a member of this tenant")).not.toBeInTheDocument()
  })
})
