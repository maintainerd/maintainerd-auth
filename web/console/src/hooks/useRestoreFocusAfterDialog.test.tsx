import { useState } from "react"
import { describe, expect, it } from "vitest"
import { render, screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, Button, DropdownMenu, DropdownMenuItem, DropdownMenuTrigger } from "@maintainerd/maintainerd-ui"
import { DropdownMenuContent } from "@/components/dropdown-menu"
import { useRestoreFocusAfterDialog } from "./useRestoreFocusAfterDialog"

// Opened from state, with no DialogTrigger: the shape of PermissionListing's dialog.
function Page() {
  useRestoreFocusAfterDialog()
  const [open, setOpen] = useState(false)
  return (
    <>
      <Button onClick={() => setOpen(true)}>New Permission</Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Add Permission</DialogTitle>
            <DialogDescription>Pick one</DialogDescription>
          </DialogHeader>
          <Button onClick={() => setOpen(false)}>Cancel</Button>
        </DialogContent>
      </Dialog>
    </>
  )
}

// Opened from a row menu item: the shape of RowActions (C-EVT-42).
function MenuPage() {
  useRestoreFocusAfterDialog()
  const [open, setOpen] = useState(false)
  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button>Open menu</Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent>
          <DropdownMenuItem onClick={() => setOpen(true)}>Disable Route</DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      {open && (
        <Dialog open onOpenChange={setOpen}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Disable Route</DialogTitle>
              <DialogDescription>Sure?</DialogDescription>
            </DialogHeader>
            <Button onClick={() => setOpen(false)}>Cancel</Button>
          </DialogContent>
        </Dialog>
      )}
    </>
  )
}

describe("useRestoreFocusAfterDialog (UIX-236)", () => {
  it("returns focus to the menu's trigger for a dialog opened from a menu item, not to the gone item", async () => {
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    render(<MenuPage />)
    const trigger = screen.getByRole("button", { name: "Open menu" })
    trigger.focus()
    await user.keyboard("{Enter}")
    expect(await screen.findByRole("menuitem", { name: "Disable Route" })).toHaveFocus()
    await user.keyboard("{Enter}")
    const dialog = await screen.findByRole("dialog", { name: "Disable Route" })
    await waitFor(() => expect(dialog.contains(document.activeElement)).toBe(true))
    await user.keyboard("{Escape}")
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument())
    await waitFor(() => expect(trigger).toHaveFocus())
  })

  it("returns focus to the opener after Escape", async () => {
    const user = userEvent.setup()
    render(<Page />)
    const opener = screen.getByRole("button", { name: "New Permission" })
    opener.focus()
    await user.keyboard("{Enter}")
    expect(await screen.findByRole("dialog")).toBeInTheDocument()
    await user.keyboard("{Escape}")
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument())
    await waitFor(() => expect(opener).toHaveFocus())
  })

  it("returns focus to the opener after Cancel", async () => {
    const user = userEvent.setup()
    render(<Page />)
    const opener = screen.getByRole("button", { name: "New Permission" })
    await user.click(opener)
    await user.click(await screen.findByRole("button", { name: "Cancel" }))
    await waitFor(() => expect(opener).toHaveFocus())
  })
})
