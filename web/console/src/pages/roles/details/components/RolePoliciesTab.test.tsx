import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { RolePoliciesTab } from "./RolePoliciesTab"

const api = vi.hoisted(() => ({
  fetchRolePolicies: vi.fn(),
  fetchPolicyRoles: vi.fn(),
  attachRolePolicy: vi.fn(),
  detachRolePolicy: vi.fn(),
}))
vi.mock("@/services/api/role-policies", () => api)
vi.mock("@/hooks/usePolicies", () => ({
  usePolicies: () => ({
    data: { rows: [{ policy_id: "p1", name: "billing-read" }, { policy_id: "p2", name: "billing-write" }] },
  }),
}))

const u = () => userEvent.setup({ pointerEventsCheck: 0 })

describe("RolePoliciesTab (UIX-007)", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    api.fetchRolePolicies.mockResolvedValue([{ policy_id: "p1", name: "billing-read", description: "Read invoices" }])
  })

  it("lists the attached policies", async () => {
    renderWithProviders(<RolePoliciesTab roleId="r1" isSystem={false} />)
    expect(await screen.findByText("billing-read")).toBeInTheDocument()
    expect(api.fetchRolePolicies).toHaveBeenCalledWith("r1")
  })

  it("a system role offers no attach or detach, and says why", async () => {
    renderWithProviders(<RolePoliciesTab roleId="r1" isSystem />, { session: { permissions: ["role:permission:create", "role:permission:delete"] } })
    await screen.findByText("billing-read")
    expect(screen.queryByRole("button", { name: /attach policy/i })).not.toBeInTheDocument()
    expect(screen.queryByRole("button", { name: "Detach" })).not.toBeInTheDocument()
    expect(screen.getByText(/system roles are managed by the platform/i)).toBeInTheDocument()
  })

  it("without the role permission write rights, nothing is offered", async () => {
    renderWithProviders(<RolePoliciesTab roleId="r1" isSystem={false} />, { session: { permissions: ["role:read"] } })
    await screen.findByText("billing-read")
    expect(screen.queryByRole("button", { name: /attach policy/i })).not.toBeInTheDocument()
  })

  it("attaches once when Attach is double-clicked in flight (UIX-226)", async () => {
    api.attachRolePolicy.mockImplementation(() => new Promise(() => {}))
    renderWithProviders(<RolePoliciesTab roleId="r1" isSystem={false} />, { session: { permissions: ["role:permission:create", "role:permission:delete"] } })
    await screen.findByText("billing-read")
    await u().click(screen.getByRole("button", { name: /attach policy/i }))
    await u().click(screen.getByRole("combobox"))
    await u().click(await screen.findByRole("option", { name: "billing-write" }))
    await u().dblClick(within(screen.getByRole("dialog")).getByRole("button", { name: "Attach" }))
    expect(api.attachRolePolicy).toHaveBeenCalledTimes(1)
  })

  it("detaches after confirmation", async () => {
    api.detachRolePolicy.mockResolvedValue(undefined)
    renderWithProviders(<RolePoliciesTab roleId="r1" isSystem={false} />, { session: { permissions: ["role:permission:create", "role:permission:delete"] } })
    await screen.findByText("billing-read")
    await u().click(screen.getByRole("button", { name: "Detach" }))
    await u().click(within(screen.getByRole("dialog")).getByRole("button", { name: "Detach" }))
    await waitFor(() => expect(api.detachRolePolicy).toHaveBeenCalledWith("r1", "p1"))
  })
})
