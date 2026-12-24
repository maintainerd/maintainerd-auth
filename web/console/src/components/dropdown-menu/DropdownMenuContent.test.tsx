import { useState } from "react"
import { describe, expect, it, vi } from "vitest"
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
  DropdownMenu,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@maintainerd/maintainerd-ui"
import { DeleteConfirmationDialog } from "@/components/dialog"
import { DropdownMenuContent } from "./DropdownMenuContent"

const NAME = "qa-user-753654f5"

// The shape of UserHeader and RowActions: a menu item opens a type-to-confirm
// dialog from state, outside the menu.
function HeaderMenu({ onCloseAutoFocus }: { onCloseAutoFocus?: (event: Event) => void }) {
  const [open, setOpen] = useState(false)
  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button>Open actions</Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent onCloseAutoFocus={onCloseAutoFocus}>
          <DropdownMenuItem onClick={() => setOpen(true)}>Delete User</DropdownMenuItem>
          <DropdownMenuItem>Do nothing</DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      <DeleteConfirmationDialog
        open={open}
        onOpenChange={setOpen}
        onConfirm={vi.fn()}
        title="Delete User"
        description="This cannot be undone."
        itemName={NAME}
      />
    </>
  )
}

/** Lets Radix's deferred focus handling (a setTimeout after the menu unmounts) run. */
const settle = () => act(() => new Promise((resolve) => setTimeout(resolve, 20)))

describe("DropdownMenuContent", () => {
  it("leaves focus in a dialog opened from an item, so the name typed so far is kept (C-USR-47)", async () => {
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    render(<HeaderMenu />)
    const trigger = screen.getByRole("button", { name: "Open actions" })
    await user.click(trigger)

    // The item, and the first keys, before the closing menu's deferred focus has run.
    fireEvent.click(await screen.findByRole("menuitem", { name: "Delete User" }))
    const input = within(screen.getByRole("dialog", { name: "Delete User" })).getByRole<HTMLInputElement>("textbox")
    expect(input).toHaveFocus()
    fireEvent.change(input, { target: { value: "qa-user-" } })
    input.setSelectionRange(8, 8)

    await settle()

    // Radix would focus the trigger here; the dialog's trap would then refocus
    // the input with select(), and the next key would replace "qa-user-".
    expect(input).toHaveFocus()
    expect(trigger).not.toHaveFocus()
    expect([input.selectionStart, input.selectionEnd]).toEqual([8, 8])
    await user.keyboard("753654f5")
    expect(input).toHaveValue(NAME)
    expect(within(screen.getByRole("dialog")).getByRole("button", { name: "Delete" })).toBeEnabled()
  })

  it("returns focus to the trigger when the item opened no dialog", async () => {
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    render(<HeaderMenu />)
    const trigger = screen.getByRole("button", { name: "Open actions" })
    await user.click(trigger)
    await user.click(await screen.findByRole("menuitem", { name: "Do nothing" }))
    await settle()
    await waitFor(() => expect(trigger).toHaveFocus())
  })

  it("lets the caller's onCloseAutoFocus decide first", async () => {
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    const onCloseAutoFocus = vi.fn((event: Event) => event.preventDefault())
    render(<HeaderMenu onCloseAutoFocus={onCloseAutoFocus} />)
    const trigger = screen.getByRole("button", { name: "Open actions" })
    await user.click(trigger)
    await user.click(await screen.findByRole("menuitem", { name: "Do nothing" }))
    await settle()
    expect(onCloseAutoFocus).toHaveBeenCalled()
    expect(trigger).not.toHaveFocus()
  })

  it("still returns focus to its trigger for a menu inside a dialog", async () => {
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    render(
      <Dialog open>
        <DialogContent>
          <DialogTitle>Edit</DialogTitle>
          <DialogDescription>A dialog with a menu in it</DialogDescription>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button>More</Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent>
              <DropdownMenuItem>Duplicate</DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </DialogContent>
      </Dialog>,
    )
    const trigger = screen.getByRole("button", { name: "More" })
    await user.click(trigger)
    await user.click(await screen.findByRole("menuitem", { name: "Duplicate" }))
    await settle()
    await waitFor(() => expect(trigger).toHaveFocus())
  })
})
