import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"

import { renderWithProviders } from "@/test/utils"
import { AddMemberDialog } from "./AddMemberDialog"
import type { TenantEntity } from "@/services/api/tenants/types"

const { addMemberMutateAsync, useCandidatesMock, useTenantMembersMock, currentTenantMock, showSuccessMock, showErrorMock } =
  vi.hoisted(() => ({
    addMemberMutateAsync: vi.fn(),
    useCandidatesMock: vi.fn(),
    useTenantMembersMock: vi.fn(),
    currentTenantMock: vi.fn(),
    showSuccessMock: vi.fn(),
    showErrorMock: vi.fn(),
  }))

vi.mock("@/hooks/useTenantMembers", () => ({
  useAddTenantMember: () => ({ mutateAsync: addMemberMutateAsync, isPending: false }),
  useTenantMembers: (...args: unknown[]) => useTenantMembersMock(...args),
}))

vi.mock("@/hooks/useUsers", () => ({
  useMembershipCandidates: (...args: unknown[]) => useCandidatesMock(...args),
}))

vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showSuccess: showSuccessMock, showError: showErrorMock }),
}))

vi.mock("@/hooks/useTenant", () => ({ useTenant: () => ({ currentTenant: currentTenantMock() }) }))

function makeTenant(is_system: boolean): TenantEntity {
  return {
    tenant_id: "t-1",
    name: is_system ? "system" : "acme-corp",
    display_name: is_system ? "System" : "Acme Corporation",
    description: "A tenant",
    status: "active",
    is_system,
    created_at: "",
    updated_at: "",
  }
}

const USER = {
  user_id: "u-1",
  username: "ada",
  fullname: "Ada Lovelace",
  email: "ada@example.com",
}

beforeEach(() => {
  vi.clearAllMocks()
  useCandidatesMock.mockReturnValue({ data: { rows: [USER] }, isLoading: false })
  useTenantMembersMock.mockReturnValue({ data: { data: { rows: [] } } })
})

describe("AddMemberDialog in the system tenant", () => {
  beforeEach(() => currentTenantMock.mockReturnValue(makeTenant(true)))

  it("offers the user picker, because these users really are eligible", () => {
    renderWithProviders(<AddMemberDialog open onOpenChange={vi.fn()} />)

    expect(screen.getByText("Ada Lovelace")).toBeInTheDocument()
    expect(screen.getByPlaceholderText("Search users by name or email…")).toBeInTheDocument()
  })

  it("submits the selected user", async () => {
    addMemberMutateAsync.mockResolvedValue({})
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<AddMemberDialog open onOpenChange={vi.fn()} />)

    await user.click(screen.getByText("Ada Lovelace"))
    await user.click(screen.getByRole("button", { name: /Add Member/i }))

    expect(addMemberMutateAsync).toHaveBeenCalledWith({ user_id: "u-1", role: "member" })
  })
})

// The picker is sourced from /users/membership-candidates — the SYSTEM-tenant
// users that tenant.CreateByUserUUID actually accepts. It used to be sourced
// from the caller's own tenant, so outside the system tenant every option was
// guaranteed to 403 and the dialog had to block itself entirely. Both the
// blocking and the doomed options are gone.
describe("AddMemberDialog outside the system tenant", () => {
  beforeEach(() => currentTenantMock.mockReturnValue(makeTenant(false)))

  it("still offers a picker, because candidates come from the system tenant", () => {
    renderWithProviders(<AddMemberDialog open onOpenChange={vi.fn()} />)

    expect(screen.getByText("Ada Lovelace")).toBeInTheDocument()
    expect(screen.getByPlaceholderText("Search users by name or email…")).toBeInTheDocument()
    expect(screen.queryByRole("alert")).not.toBeInTheDocument()
  })

  it("submits a candidate that the backend will accept", async () => {
    addMemberMutateAsync.mockResolvedValue({})
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<AddMemberDialog open onOpenChange={vi.fn()} />)

    await user.click(screen.getByText("Ada Lovelace"))
    await user.click(screen.getByRole("button", { name: /Add Member/i }))

    expect(addMemberMutateAsync).toHaveBeenCalledWith({ user_id: "u-1", role: "member" })
  })

  it("keeps the submit disabled until a candidate is chosen", () => {
    renderWithProviders(<AddMemberDialog open onOpenChange={vi.fn()} />)
    expect(screen.getByRole("button", { name: /Add Member/i })).toBeDisabled()
  })
})

// The candidates query is gated on `open` so closing the dialog does not keep a
// system-tenant user list in flight.
describe("AddMemberDialog query gating", () => {
  beforeEach(() => currentTenantMock.mockReturnValue(makeTenant(false)))

  it("does not fetch candidates while closed", () => {
    renderWithProviders(<AddMemberDialog open={false} onOpenChange={vi.fn()} />)
    expect(useCandidatesMock).toHaveBeenCalledWith(expect.anything(), { enabled: false })
  })
})

// UIX-268: a member is the tenant's own copy of a pool user, with another user_id,
// so an existing member is recognised by the email or the username both share.
describe("AddMemberDialog existing members (UIX-268)", () => {
  beforeEach(() => currentTenantMock.mockReturnValue(makeTenant(false)))

  const memberCopy = (overrides: Record<string, string>) => ({
    data: { data: { rows: [{ tenant_member_id: "tm-1", role: "member", user: { user_id: "copy-of-u-1", username: "other", email: "other@example.com", ...overrides } }] } },
  })

  it("hides a candidate whose copy is already a member, matched on email without regard to case", () => {
    useTenantMembersMock.mockReturnValue(memberCopy({ email: "ADA@example.com" }))
    renderWithProviders(<AddMemberDialog open onOpenChange={vi.fn()} />)

    expect(screen.queryByText("Ada Lovelace")).not.toBeInTheDocument()
    expect(screen.getByText("All active users have already been added as members")).toBeInTheDocument()
  })

  it("hides a candidate matched on username alone", () => {
    useTenantMembersMock.mockReturnValue(memberCopy({ username: "ADA" }))
    renderWithProviders(<AddMemberDialog open onOpenChange={vi.fn()} />)

    expect(screen.queryByText("Ada Lovelace")).not.toBeInTheDocument()
  })

  it("keeps offering a candidate who is not a member", () => {
    useTenantMembersMock.mockReturnValue(memberCopy({}))
    renderWithProviders(<AddMemberDialog open onOpenChange={vi.fn()} />)

    expect(screen.getByText("Ada Lovelace")).toBeInTheDocument()
  })
})

// UIX-267: a fast double click lands before the button re-renders disabled.
describe("AddMemberDialog double click (UIX-267)", () => {
  beforeEach(() => currentTenantMock.mockReturnValue(makeTenant(false)))

  it("sends one request for a double click", async () => {
    let finish: (value: unknown) => void = () => {}
    addMemberMutateAsync.mockImplementation(() => new Promise((resolve) => { finish = resolve }))
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<AddMemberDialog open onOpenChange={vi.fn()} />)

    await user.click(screen.getByText("Ada Lovelace"))
    await user.dblClick(screen.getByRole("button", { name: /Add Member/i }))
    finish({})

    expect(addMemberMutateAsync).toHaveBeenCalledTimes(1)
  })
})
