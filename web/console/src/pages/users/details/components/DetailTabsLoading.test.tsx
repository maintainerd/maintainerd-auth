/**
 * The detail tabs that had no tests: each one's wait is the shared list
 * skeleton, announced as a status (UIX-111), and a failed load says so.
 */
import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen } from "@testing-library/react"
import { renderWithProviders } from "@/test/utils"
import { UserConsents } from "./UserConsents"
import { UserTrustedDevices } from "./UserTrustedDevices"
import { PolicyRolesTab } from "@/pages/policies/details/components/PolicyRolesTab"
import { WebhookDeliveries } from "@/pages/webhooks/details/components/WebhookDeliveries"

const m = vi.hoisted(() => ({
  consents: vi.fn(),
  devices: vi.fn(),
  policyRoles: vi.fn(),
  deliveries: vi.fn(),
  idle: () => ({ mutate: () => {}, mutateAsync: async () => {}, isPending: false }),
}))

vi.mock("@/hooks/useUsers", () => ({
  useUserConsents: () => m.consents(),
  useWithdrawUserConsent: m.idle,
  useUserTrustedDevices: () => m.devices(),
  useRevokeUserDevice: m.idle,
}))
vi.mock("@/hooks/useRolePolicies", () => ({ usePolicyRoles: () => m.policyRoles() }))
vi.mock("@/hooks/useWebhooks", () => ({
  useWebhookDeliveries: () => m.deliveries(),
  useReplayWebhookDelivery: m.idle,
}))

const loading = { data: undefined, isLoading: true, isError: false, refetch: vi.fn() }
const failed = { data: undefined, isLoading: false, isError: true, refetch: vi.fn() }

const TABS = [
  { name: "UserConsents", hook: m.consents, ui: <UserConsents userId="u1" /> },
  { name: "UserTrustedDevices", hook: m.devices, ui: <UserTrustedDevices userId="u1" /> },
  { name: "PolicyRolesTab", hook: m.policyRoles, ui: <PolicyRolesTab policyId="p1" /> },
  { name: "WebhookDeliveries", hook: m.deliveries, ui: <WebhookDeliveries webhookId="w1" /> },
]

describe.each(TABS)("$name", ({ hook, ui }) => {
  beforeEach(() => vi.clearAllMocks())

  it("announces the wait with the list skeleton", () => {
    hook.mockReturnValue(loading)
    renderWithProviders(ui)
    const status = screen.getByRole("status")
    expect(status).toHaveTextContent("Loading")
    expect(status.querySelector("[data-slot=list-skeleton]")).toBeTruthy()
  })

  it("drops the skeleton once the load fails", () => {
    hook.mockReturnValue(failed)
    renderWithProviders(ui)
    expect(screen.queryByRole("status")).not.toBeInTheDocument()
  })
})
