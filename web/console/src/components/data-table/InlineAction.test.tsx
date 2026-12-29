import { describe, expect, it, vi } from "vitest"
import { render, screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { Trash2 } from "lucide-react"
import { InlineAction } from "./InlineAction"

const item = (own = {}) => ({ key: "x", label: "Sign out of this device", icon: Trash2, onSelect: vi.fn().mockResolvedValue(undefined), ...own })

describe("InlineAction", () => {
  it("is nothing for a caller without the action", () => {
    const { container } = render(<InlineAction />)
    expect(container).toBeEmptyDOMElement()
  })

  it("runs at once when nothing has to be confirmed", async () => {
    const action = item()
    render(<InlineAction item={action} />)
    await userEvent.setup().click(screen.getByRole("button", { name: "Sign out of this device" }))
    expect(action.onSelect).toHaveBeenCalledOnce()
  })

  it("keeps the full name behind a short text, asks first, and closes when it is done", async () => {
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    const action = item({ destructive: true, confirm: { title: "Sign out?", description: "It has to sign in again.", confirmText: "Yes, sign out" } })
    render(<InlineAction item={action} label="Sign out" variant="outline" />)
    const button = screen.getByRole("button", { name: "Sign out of this device" })
    expect(button).toHaveTextContent("Sign out")
    await user.click(button)
    expect(action.onSelect).not.toHaveBeenCalled()
    await user.click(within(screen.getByRole("dialog", { name: "Sign out?" })).getByRole("button", { name: "Yes, sign out" }))
    expect(action.onSelect).toHaveBeenCalledOnce()
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument())
  })
})
