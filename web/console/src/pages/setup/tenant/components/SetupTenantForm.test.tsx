import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"

const { postMock } = vi.hoisted(() => ({ postMock: vi.fn() }))

// Mock the HTTP client, not the hook, so the test sees the header the wizard
// really sends.
vi.mock("@/services/api/client", () => ({
  get: vi.fn(),
  post: postMock,
  put: vi.fn(),
  deleteRequest: vi.fn(),
}))

import SetupTenantForm from "./SetupTenantForm"
import { getSetupToken, setSetupToken } from "@/services"

async function fillTenant(user: ReturnType<typeof userEvent.setup>) {
  await user.type(screen.getByLabelText(/^tenant name/i), "acme")
  await user.type(screen.getByLabelText(/^display name/i), "Acme")
}

describe("SetupTenantForm setup token (D13)", () => {
  beforeEach(() => {
    postMock.mockReset()
    postMock.mockResolvedValue({ success: true, data: {} })
    setSetupToken("")
  })

  it("hides the field when the instance needs no token and sends no header", async () => {
    const user = userEvent.setup()
    renderWithProviders(<SetupTenantForm />)

    expect(screen.queryByLabelText(/setup token/i)).not.toBeInTheDocument()
    await fillTenant(user)
    await user.click(screen.getByRole("button", { name: /create tenant/i }))

    await waitFor(() => expect(postMock).toHaveBeenCalled())
    expect(postMock.mock.calls[0][2]).toBeUndefined()
  })

  it("requires the token when the instance asks for one", async () => {
    const user = userEvent.setup()
    renderWithProviders(<SetupTenantForm tokenRequired />)

    expect(screen.getByLabelText(/setup token/i)).toBeInTheDocument()
    await fillTenant(user)
    await user.click(screen.getByRole("button", { name: /create tenant/i }))

    expect(await screen.findByText("Setup token is required")).toBeInTheDocument()
    expect(postMock).not.toHaveBeenCalled()
  })

  it("sends the token in X-Setup-Token", async () => {
    const user = userEvent.setup()
    renderWithProviders(<SetupTenantForm tokenRequired />)

    await user.type(screen.getByLabelText(/setup token/i), "  s3cret-bootstrap  ")
    await fillTenant(user)
    await user.click(screen.getByRole("button", { name: /create tenant/i }))

    await waitFor(() => expect(postMock).toHaveBeenCalled())
    expect(postMock.mock.calls[0][2]).toEqual({ headers: { "X-Setup-Token": "s3cret-bootstrap" } })
  })

  it("puts a refused token on its field and forgets it (UIX-333)", async () => {
    postMock.mockRejectedValue(Object.assign(new Error("a valid setup token is required"), { status: 401 }))
    const user = userEvent.setup()
    renderWithProviders(<SetupTenantForm tokenRequired />)

    await user.type(screen.getByLabelText(/setup token/i), "nope")
    await fillTenant(user)
    await user.click(screen.getByRole("button", { name: /create tenant/i }))

    expect(await screen.findByText("This is not the setup token of this instance")).toBeInTheDocument()
    expect(getSetupToken()).toBe("")
  })
})
