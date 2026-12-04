import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { SigningKeysPanel } from "./SigningKeysPanel"

const api = vi.hoisted(() => ({
  fetchSigningKeys: vi.fn(),
  rotateSigningKey: vi.fn(),
  retireSigningKey: vi.fn(),
  markSigningKeyCompromised: vi.fn(),
}))
vi.mock("@/services/api/signing-keys", () => api)

const key = (kid: string, signing: boolean) => ({
  kid, signing, algorithm: "RS256", use: "sig", status: "active", public_key_pem: "", created_at: "2026-12-01T00:00:00Z",
})

const u = () => userEvent.setup({ pointerEventsCheck: 0 })

describe("SigningKeysPanel (UIX-006)", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    api.fetchSigningKeys.mockResolvedValue([key("kid-new", true), key("kid-old", false)])
  })

  it("marks the signing key and offers no retire for it", async () => {
    renderWithProviders(<SigningKeysPanel />)
    const signer = (await screen.findByText("kid-new")).closest("[data-md-listing-item], div")!.parentElement!.parentElement!
    expect(within(signer).getByText("Signing")).toBeInTheDocument()
    expect(screen.getByText("Verifying")).toBeInTheDocument()
    // One retire button: the verifying key's.
    expect(screen.getAllByRole("button", { name: "Retire" })).toHaveLength(1)
  })

  it("rotates after confirmation and refetches the list", async () => {
    api.rotateSigningKey.mockResolvedValue(undefined)
    renderWithProviders(<SigningKeysPanel />)
    await screen.findByText("kid-new")
    await u().click(screen.getByRole("button", { name: /rotate key/i }))
    await u().click(within(screen.getByRole("dialog")).getByRole("button", { name: "Rotate key" }))
    await waitFor(() => expect(api.rotateSigningKey).toHaveBeenCalled())
    await waitFor(() => expect(api.fetchSigningKeys).toHaveBeenCalledTimes(2))
  })

  it("marking compromised requires typing the kid", async () => {
    api.markSigningKeyCompromised.mockResolvedValue(undefined)
    renderWithProviders(<SigningKeysPanel />)
    await screen.findByText("kid-old")
    await u().click(screen.getAllByRole("button", { name: "Mark compromised" })[1])
    const dialog = screen.getByRole("dialog")
    const confirm = within(dialog).getByRole("button", { name: "Mark compromised" })
    expect(confirm).toBeDisabled()
    await u().type(within(dialog).getByRole("textbox"), "kid-old")
    await u().click(confirm)
    await waitFor(() => expect(api.markSigningKeyCompromised).toHaveBeenCalledWith("kid-old"))
  })
})
