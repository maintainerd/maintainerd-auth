import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"

import { renderWithProviders } from "@/test/utils"
import { InviteMemberDialog, UpdateMemberRoleDialog } from "./MemberRoleDialogs"
import { TransferOwnershipDialog } from "./TransferOwnershipDialog"
import type { TenantMember } from "@/services/api/tenants/members"

const { updateRoleMock, inviteMock, transferMock, membersMock } = vi.hoisted(() => ({
  updateRoleMock: vi.fn(),
  inviteMock: vi.fn(),
  transferMock: vi.fn(),
  membersMock: vi.fn(),
}))

vi.mock("@/hooks/useTenantMembers", () => ({
  useUpdateTenantMemberRole: () => ({ mutateAsync: updateRoleMock, isPending: false }),
  useInviteTenantMember: () => ({ mutateAsync: inviteMock, isPending: false }),
  useTransferTenantOwnership: () => ({ mutateAsync: transferMock, isPending: false }),
  useTenantMembers: (...args: unknown[]) => membersMock(...args),
}))
vi.mock("@/hooks/useToast", () => ({ useToast: () => ({ showSuccess: vi.fn(), showError: vi.fn() }) }))

function member(id: string, role: TenantMember["role"], name: string): TenantMember {
  return {
    tenant_member_id: id,
    role,
    created_at: "",
    updated_at: "",
    user: { user_id: `u-${id}`, username: name.toLowerCase(), fullname: name, email: `${name.toLowerCase()}@example.com`, status: "active" },
  } as TenantMember
}

// One pending promise per test, resolved after the double click, so the second
// click lands while the first request is still in flight (UIX-267).
function pending(mock: ReturnType<typeof vi.fn>) {
  let finish: (value?: unknown) => void = () => {}
  mock.mockImplementation(() => new Promise((resolve) => { finish = resolve }))
  return () => finish({})
}

beforeEach(() => {
  vi.clearAllMocks()
  membersMock.mockReturnValue({ data: { data: { rows: [member("tm-1", "owner", "Owen"), member("tm-2", "member", "Mia")] } } })
})

describe("tenant member dialogs accept one click (UIX-267)", () => {
  it("Change role sends one request for a double click", async () => {
    const finish = pending(updateRoleMock)
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<UpdateMemberRoleDialog tenantId="t-1" member={member("tm-2", "member", "Mia")} onOpenChange={vi.fn()} />)

    // The saved role is "member"; pick "admin" so Save is enabled.
    await user.click(screen.getByRole("combobox"))
    await user.click(await screen.findByRole("option", { name: /admin/i }))
    await user.dblClick(screen.getByRole("button", { name: "Save role" }))
    finish()

    await waitFor(() => expect(updateRoleMock).toHaveBeenCalledTimes(1))
    expect(updateRoleMock).toHaveBeenCalledWith({ tenant_member_id: "tm-2", role: "admin" })
  })

  it("Invite sends one request for a double click", async () => {
    const finish = pending(inviteMock)
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<InviteMemberDialog tenantId="t-1" open onOpenChange={vi.fn()} />)

    await user.type(screen.getByLabelText(/Email/), "new@example.com")
    await user.dblClick(screen.getByRole("button", { name: "Send invitation" }))
    finish()

    await waitFor(() => expect(inviteMock).toHaveBeenCalledTimes(1))
    expect(inviteMock).toHaveBeenCalledWith({ email: "new@example.com", role: "member" })
  })

  it("Invite starts with the owner for a tenant that has none (TEN-031)", async () => {
    inviteMock.mockResolvedValue({})
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<InviteMemberDialog tenantId="t-1" open onOpenChange={vi.fn()} canInviteOwner />)

    expect(screen.getByText(/It becomes active when its owner accepts/)).toBeInTheDocument()
    await user.type(screen.getByLabelText(/Email/), "owner@example.com{Enter}")

    await waitFor(() => expect(inviteMock).toHaveBeenCalledWith({ email: "owner@example.com", role: "owner" }))
  })

  it("Transfer ownership sends one request for a double click", async () => {
    const finish = pending(transferMock)
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(
      <TransferOwnershipDialog open onOpenChange={vi.fn()} tenantId="t-1" currentOwner={member("tm-1", "owner", "Owen")} />,
    )

    await user.click(screen.getByText("Mia"))
    await user.dblClick(screen.getByRole("button", { name: "Transfer Ownership" }))
    finish()

    await waitFor(() => expect(transferMock).toHaveBeenCalledTimes(1))
    expect(transferMock).toHaveBeenCalledWith({ memberId: "tm-2", reason: undefined })
  })

  it("a second submit after the first finished is sent (the guard is released)", async () => {
    inviteMock.mockResolvedValue({})
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<InviteMemberDialog tenantId="t-1" open onOpenChange={vi.fn()} />)

    await user.type(screen.getByLabelText(/Email/), "new@example.com")
    await user.click(screen.getByRole("button", { name: "Send invitation" }))
    await waitFor(() => expect(inviteMock).toHaveBeenCalledTimes(1))
    await user.click(screen.getByRole("button", { name: "Send invitation" }))
    await waitFor(() => expect(inviteMock).toHaveBeenCalledTimes(2))
  })
})
