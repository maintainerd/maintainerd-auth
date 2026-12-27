import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"

const { postMock } = vi.hoisted(() => ({ postMock: vi.fn() }))

vi.mock("@/services/api/client", () => ({ get: vi.fn(), post: postMock, put: vi.fn(), deleteRequest: vi.fn() }))

import SetupAdminForm from "./SetupAdminForm"
import { setSetupToken } from "@/services"

const refused = Object.assign(new Error("a valid setup token is required"), { status: 401 })

async function submitAdmin(user: ReturnType<typeof userEvent.setup>) {
  await user.type(screen.getByLabelText(/^email/i), "admin@acme.test")
  await user.type(screen.getByLabelText(/^password/i), "Str0ng!Passw0rd")
  await user.type(screen.getByLabelText(/^confirm password/i), "Str0ng!Passw0rd")
  await user.click(screen.getByRole("button", { name: /complete setup/i }))
}

describe("SetupAdminForm setup token (UIX-333)", () => {
  beforeEach(() => {
    postMock.mockReset()
    postMock.mockRejectedValue(refused)
    setSetupToken("")
  })

  it("asks for the token after a reload, and again when it is refused", async () => {
    const user = userEvent.setup()
    renderWithProviders(<SetupAdminForm tokenRequired />)
    await user.type(screen.getByLabelText(/setup token/i), "nope")
    await submitAdmin(user)

    await waitFor(() => expect(postMock).toHaveBeenCalled())
    expect(postMock.mock.calls[0][2]).toEqual({ headers: { "X-Setup-Token": "nope" } })
    expect(await screen.findByText("This is not the setup token of this instance")).toBeInTheDocument()
  })

  it("reuses the token of the tenant step, and shows the field if it is refused", async () => {
    setSetupToken("stale")
    const user = userEvent.setup()
    renderWithProviders(<SetupAdminForm tokenRequired />)
    expect(screen.queryByLabelText(/setup token/i)).not.toBeInTheDocument()
    await submitAdmin(user)

    expect(await screen.findByText("This is not the setup token of this instance")).toBeInTheDocument()
    expect(screen.getByLabelText(/setup token/i)).toBeInTheDocument()
  })
})
