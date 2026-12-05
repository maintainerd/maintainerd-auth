import { describe, it, expect, vi, beforeEach } from "vitest"
import { renderHook } from "@testing-library/react"
import { useConsoleSignIn } from "./useConsoleSignIn"

const oauth = vi.hoisted(() => ({
  startConsoleOAuthLogin: vi.fn(),
  tryConsoleSilentOAuthLogin: vi.fn(),
  exchangeAuthorizationCode: vi.fn(),
}))
const tenant = vi.hoisted(() => ({ value: {} as Record<string, unknown> }))
vi.mock("@/services/api/oauth", () => oauth)
vi.mock("@/hooks/useTenant", () => ({ useTenant: () => tenant.value }))

// The sign-in flows reach the OAuth service through this hook (UIX-014); the
// options come from the boot, never from the page.
describe("useConsoleSignIn", () => {
  beforeEach(() => vi.clearAllMocks())

  it("starts and silently retries the sign-in with the tenant's console client and identity origin", async () => {
    tenant.value = {
      currentTenant: { name: "acme" },
      consoleClient: { client_id: "console-acme" },
      identityUrl: "https://acme.identity.test",
    }
    const { result } = renderHook(() => useConsoleSignIn())
    expect(result.current.canStart).toBe(true)

    await result.current.start("/users")
    await result.current.trySilent("/roles")

    const expected = { tenantId: "acme", clientId: "console-acme", identityUrl: "https://acme.identity.test" }
    expect(oauth.startConsoleOAuthLogin).toHaveBeenCalledWith({ ...expected, returnTo: "/users" })
    expect(oauth.tryConsoleSilentOAuthLogin).toHaveBeenCalledWith({ ...expected, returnTo: "/roles" })
    expect(result.current.exchangeCode).toBe(oauth.exchangeAuthorizationCode)
  })

  it("refuses to start without a resolved tenant", () => {
    tenant.value = { currentTenant: null, consoleClient: null, identityUrl: null }
    const { result } = renderHook(() => useConsoleSignIn())
    expect(result.current.canStart).toBe(false)
    expect(() => result.current.start()).toThrow(/No tenant resolved/)
    expect(oauth.startConsoleOAuthLogin).not.toHaveBeenCalled()
  })
})
