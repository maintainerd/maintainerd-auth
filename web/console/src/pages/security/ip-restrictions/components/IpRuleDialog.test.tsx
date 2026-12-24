/** UIX-291: a double click on Add Rule / Update sends one request. */
import { describe, it, expect, vi } from "vitest"
import { screen, waitFor, fireEvent } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { IpRuleDialog } from "./IpRuleDialog"

const u = () => userEvent.setup({ pointerEventsCheck: 0 })

describe("IpRuleDialog", () => {
  it("sends one submit for a fast double click", async () => {
    let release!: () => void
    const onSubmit = vi.fn(() => new Promise<void>((resolve) => { release = resolve }))
    renderWithProviders(<IpRuleDialog open onOpenChange={vi.fn()} onSubmit={onSubmit} />)
    await u().type(screen.getByLabelText(/ip address/i), "203.0.113.7")
    await u().type(screen.getByLabelText(/description/i), "Office")
    const add = screen.getByRole("button", { name: "Add Rule" })
    fireEvent.click(add)
    fireEvent.click(add)
    await waitFor(() => expect(onSubmit).toHaveBeenCalledTimes(1))
    await new Promise((r) => setTimeout(r, 50))
    expect(onSubmit).toHaveBeenCalledTimes(1)
    release()
  })

  it("submits again after the first request finished", async () => {
    const onSubmit = vi.fn().mockResolvedValue(undefined)
    renderWithProviders(<IpRuleDialog open onOpenChange={vi.fn()} onSubmit={onSubmit} />)
    await u().type(screen.getByLabelText(/ip address/i), "203.0.113.7")
    await u().type(screen.getByLabelText(/description/i), "Office")
    await u().click(screen.getByRole("button", { name: "Add Rule" }))
    await waitFor(() => expect(onSubmit).toHaveBeenCalledTimes(1))
    await u().click(screen.getByRole("button", { name: "Add Rule" }))
    await waitFor(() => expect(onSubmit).toHaveBeenCalledTimes(2))
  })
})
