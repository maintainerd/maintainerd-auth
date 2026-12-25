import { useState } from "react"
import { describe, expect, it } from "vitest"
import { render, screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, Button } from "@maintainerd/maintainerd-ui"
import { useRestoreFocusAfterDialog } from "./useRestoreFocusAfterDialog"

// Opened from state, with no DialogTrigger: the shape of the MFA remove dialogs.
function Page() {
  useRestoreFocusAfterDialog()
  const [open, setOpen] = useState(false)
  return (
    <>
      <Button onClick={() => setOpen(true)}>Remove authenticator app</Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Remove</DialogTitle>
            <DialogDescription>Sure?</DialogDescription>
          </DialogHeader>
          <Button onClick={() => setOpen(false)}>Cancel</Button>
        </DialogContent>
      </Dialog>
    </>
  )
}

describe("useRestoreFocusAfterDialog (UIX-307)", () => {
  it("returns focus to the opener after Escape", async () => {
    const user = userEvent.setup()
    render(<Page />)
    const opener = screen.getByRole("button", { name: "Remove authenticator app" })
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
    const opener = screen.getByRole("button", { name: "Remove authenticator app" })
    await user.click(opener)
    await user.click(await screen.findByRole("button", { name: "Cancel" }))
    await waitFor(() => expect(opener).toHaveFocus())
  })
})
