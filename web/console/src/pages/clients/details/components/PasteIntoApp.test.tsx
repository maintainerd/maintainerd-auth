import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"
import { renderWithProviders } from "@/test/utils"
import { PasteIntoApp } from "./PasteIntoApp"

const toast = vi.hoisted(() => ({ showSuccess: vi.fn(), showError: vi.fn() }))
vi.mock("@/hooks/useToast", () => ({ useToast: () => toast }))

const props = { issuer: "https://auth.acme.test", clientId: "cid" }

describe("PasteIntoApp", () => {
  beforeEach(() => vi.clearAllMocks())

  it("copies every line, with the secret while it is known", async () => {
    const user = userEvent.setup()
    renderWithProviders(<PasteIntoApp {...props} hasSecret secret="s3cret" redirectUri="https://app.acme.test/callback" />)
    await user.click(screen.getByRole("button", { name: "Copy all lines" }))
    expect(toast.showSuccess).toHaveBeenCalledWith("Settings copied to clipboard")
    await expect(navigator.clipboard.readText()).resolves.toBe(
      "AUTH_ISSUER=https://auth.acme.test\nAUTH_CLIENT_ID=cid\nAUTH_CLIENT_SECRET=s3cret\nAUTH_REDIRECT_URI=https://app.acme.test/callback",
    )
  })

  it("holds a placeholder for a secret that is not known any more", () => {
    renderWithProviders(<PasteIntoApp {...props} hasSecret />)
    expect(screen.getByRole("region", { name: "Paste into your app" })).toHaveTextContent("AUTH_CLIENT_SECRET=your-secret")
  })

  it("has no line for a secret or an address that there is none of", () => {
    renderWithProviders(<PasteIntoApp {...props} />)
    expect(screen.getByRole("region")).not.toHaveTextContent(/SECRET|REDIRECT/)
  })

  it("says so when the browser does not let it copy", async () => {
    const user = userEvent.setup()
    const refused = new Error("not allowed")
    vi.spyOn(navigator.clipboard, "writeText").mockRejectedValueOnce(refused)
    renderWithProviders(<PasteIntoApp {...props} />)
    await user.click(screen.getByRole("button", { name: "Copy all lines" }))
    expect(toast.showError).toHaveBeenCalledWith(refused)
    expect(toast.showSuccess).not.toHaveBeenCalled()
  })
})
