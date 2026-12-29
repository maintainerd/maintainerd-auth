import { beforeEach, describe, expect, it, vi } from "vitest"
import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import type { User } from "@/services/api/users/types"
import { UserOverview } from "./UserOverview"

const mocks = vi.hoisted(() => ({
  data: {} as Record<"identities" | "mfa" | "sessions" | "roles", unknown>,
  forcePassword: vi.fn(), resetMethod: vi.fn(), revoke: vi.fn(), revokeAll: vi.fn(), showSuccess: vi.fn(), showError: vi.fn(),
}))
const mutation = (mutateAsync: unknown) => ({ mutateAsync, isPending: false })
vi.mock("@/hooks/useUsers", () => ({
  useUserIdentities: () => mocks.data.identities,
  useUserMFA: () => mocks.data.mfa,
  useUserSessions: () => mocks.data.sessions,
  useUserRoles: () => mocks.data.roles,
  useUserProfiles: () => ({ data: { rows: [{ is_default: true, first_name: "Ana", last_name: "Cruz" }] } }),
  useForcePasswordChange: () => mutation(mocks.forcePassword),
  useResetUserMfa: () => mutation(vi.fn()),
  useResetUserMfaMethod: () => mutation(mocks.resetMethod),
  useRevokeUserSession: () => mutation(mocks.revoke),
  useRevokeAllUserSessions: () => mutation(mocks.revokeAll),
}))
vi.mock("@/hooks/useToast", () => ({ useToast: () => ({ showSuccess: mocks.showSuccess, showError: mocks.showError }) }))

const IPHONE = "Mozilla/5.0 (iPhone; CPU iPhone OS 26_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.0 Mobile/15E148 Safari/604.1"
const session = (n: number, own = {}) => ({ session_id: `s${n}`, user_agent: IPHONE, ip_address: "203.0.113.7", created_at: "2026-12-29T10:00:00Z", ...own })
const ready = (data: unknown) => ({ data, isLoading: false, isError: false })
const account = { user_id: "u1", username: "ana", email: "ana@example.com", status: "active" } as unknown as User
const onOpenTab = vi.fn()

const show = () => {
  renderWithProviders(<UserOverview user={account} userId="u1" onOpenTab={onOpenTab} />)
  return userEvent.setup({ pointerEventsCheck: 0 })
}

beforeEach(() => {
  vi.clearAllMocks()
  for (const fn of [mocks.forcePassword, mocks.resetMethod, mocks.revoke, mocks.revokeAll]) fn.mockResolvedValue(undefined)
  mocks.data = {
    identities: ready({ rows: [
      { user_identity_id: "i1", provider: "maintainerd", created_at: "2026-12-01T00:00:00Z" },
      { user_identity_id: "i2", provider: "google", identity_provider_name: "Google Workspace", created_at: "2026-12-02T00:00:00Z" },
      { user_identity_id: "i3", provider: "github", created_at: "2026-12-02T00:00:00Z" },
    ] }),
    mfa: ready({ is_totp_enabled: true, is_sms_enabled: false, is_email_otp_enabled: false, is_webauthn_enabled: true, webauthn_keys: [{ name: "Work laptop" }], backup_codes_count: 8 }),
    sessions: ready([session(1), session(2, { user_agent: null, ip_address: "" })]),
    roles: ready({ rows: [{ role_id: "r1", name: "editor", description: "Writes things" }] }),
  }
})

describe("UserOverview", () => {
  it("answers how someone signs in, where, and what they may do", () => {
    show()
    expect(screen.getByRole("heading", { name: "How Ana signs in" })).toBeInTheDocument()
    for (const text of ["Password", "Google Workspace", "github", "Work laptop"]) expect(screen.getByText(text)).toBeInTheDocument()
    expect(screen.getByRole("heading", { name: "Signed in on 2 devices" })).toBeInTheDocument()
    expect(screen.getByText(/Unknown address/)).toBeInTheDocument()
    expect(screen.getByRole("link", { name: "editor" })).toHaveAttribute("href", "/roles/r1")
  })

  it("asks before each action and says what was done", async () => {
    const user = show()
    const act = async (button: HTMLElement) => {
      await user.click(button)
      const dialog = screen.getByRole("dialog")
      await user.click(within(dialog).getAllByRole("button").filter((b) => !/cancel|close/i.test(b.textContent + (b.getAttribute("aria-label") ?? ""))).at(-1)!)
      await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument())
    }
    await act(screen.getByRole("button", { name: "Force Password Change" }))
    expect(mocks.forcePassword).toHaveBeenCalledWith("u1")
    await act(screen.getAllByText("Reset")[0])
    expect(mocks.resetMethod).toHaveBeenCalledWith({ userId: "u1", method: "totp" })
    await act(screen.getAllByText("Sign out")[0])
    expect(mocks.revoke).toHaveBeenCalledWith({ userId: "u1", sessionId: "s1" })
    await act(screen.getByText("Sign out everywhere"))
    expect(mocks.revokeAll).toHaveBeenCalledWith("u1")
    expect(mocks.showSuccess).toHaveBeenCalledTimes(4)
    mocks.forcePassword.mockRejectedValueOnce(new Error("down"))
    await act(screen.getByRole("button", { name: "Force Password Change" }))
    expect(mocks.showError).toHaveBeenCalledOnce()
  })

  it("shows the first five devices and leads to the rest, and to the roles", async () => {
    mocks.data.sessions = ready([1, 2, 3, 4, 5, 6, 7].map((n) => session(n)))
    mocks.data.roles = ready({ rows: [] })
    const user = show()
    expect(screen.getAllByText("Sign out")).toHaveLength(5)
    await user.click(screen.getByRole("button", { name: "Show all 7" }))
    await user.click(screen.getByRole("button", { name: "Open Roles" }))
    expect(onOpenTab.mock.calls).toEqual([["sessions"], ["roles"]])
  })

  it("says so when a password alone is enough, and when a part could not be read", () => {
    mocks.data.mfa = ready({ backup_codes_count: 0 })
    mocks.data.sessions = { isLoading: false, isError: true }
    mocks.data.roles = { isLoading: true, isError: false }
    show()
    expect(screen.getByText("No second step")).toBeInTheDocument()
    expect(screen.getByRole("heading", { name: "Sessions" })).toBeInTheDocument()
    expect(document.querySelector(".text-destructive")).toHaveTextContent(/./)
  })
})
