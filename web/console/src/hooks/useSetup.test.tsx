import { describe, it, expect, vi, beforeEach } from "vitest"
import { renderHook, act } from "@testing-library/react"

const { createAdminMock, completeSetupMock } = vi.hoisted(() => ({ createAdminMock: vi.fn(), completeSetupMock: vi.fn() }))

vi.mock("@/services", () => ({
  createAdmin: createAdminMock,
  completeSetup: completeSetupMock,
  createTenantWithDefaults: vi.fn(),
  getSetupStatus: vi.fn(),
  getSetupToken: vi.fn(),
  setSetupToken: vi.fn(),
}))
vi.mock("@/hooks/useToast", () => ({ useToast: () => ({ showError: vi.fn(), showSuccess: vi.fn() }) }))
vi.mock("react-router-dom", () => ({ useNavigate: () => vi.fn() }))

import { useSetupAdmin } from "./useSetup"

beforeEach(() => {
  vi.clearAllMocks()
  Object.defineProperty(window, "location", { value: { replace: vi.fn() }, writable: true })
})

// UIX-259: the console used to send the email as the username, which the server
// refuses ("@"). It sends the email and leaves the username to the server, which
// derives one (AUN-023).
describe("createAdminAccount (UIX-259)", () => {
  it("sends the email without a username, then completes setup", async () => {
    createAdminMock.mockResolvedValue({})
    completeSetupMock.mockResolvedValue({})
    const { result } = renderHook(() => useSetupAdmin())

    let outcome: { success: boolean } | undefined
    await act(async () => {
      outcome = await result.current.createAdminAccount({ email: "admin@wiz.test", password: "Abcdef1!" })
    })

    expect(createAdminMock).toHaveBeenCalledTimes(1)
    const body = createAdminMock.mock.calls[0][0]
    expect(body).toMatchObject({ email: "admin@wiz.test", password: "Abcdef1!" })
    expect(body).not.toHaveProperty("username")
    expect(completeSetupMock).toHaveBeenCalledTimes(1)
    expect(outcome).toEqual({ success: true })
  })

  it("reports a refusal and does not complete setup", async () => {
    createAdminMock.mockRejectedValue(new Error("Email already used"))
    const { result } = renderHook(() => useSetupAdmin())

    let outcome: { success: boolean; message?: string } | undefined
    await act(async () => {
      outcome = await result.current.createAdminAccount({ email: "admin@wiz.test", password: "Abcdef1!" })
    })

    expect(outcome).toEqual({ success: false, message: "Email already used" })
    expect(completeSetupMock).not.toHaveBeenCalled()
  })
})
