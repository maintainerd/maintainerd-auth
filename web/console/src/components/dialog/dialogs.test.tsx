import { describe, it, expect, vi } from "vitest"
import { render, screen, fireEvent, act } from "@testing-library/react"
import { DeleteConfirmationDialog } from "./DeleteConfirmationDialog"
import { ConfirmationDialog } from "./ConfirmationDialog"

// Both confirm buttons are only disabled after the caller's mutation re-renders,
// so two clicks in one tick must still run the handler once (UIX-219).
describe("confirm dialogs run the action once on a double click", () => {
  it("DeleteConfirmationDialog", async () => {
    const onConfirm = vi.fn(() => new Promise<void>(() => {}))
    render(
      <DeleteConfirmationDialog
        open
        onOpenChange={() => {}}
        onConfirm={onConfirm}
        title="Delete"
        description="d"
        itemName="jdoe"
      />,
    )
    fireEvent.change(screen.getByRole("textbox"), { target: { value: "jdoe" } })
    const button = screen.getByRole("button", { name: "Delete" })
    await act(async () => {
      fireEvent.click(button)
      fireEvent.click(button)
    })
    expect(onConfirm).toHaveBeenCalledTimes(1)
  })

  it("ConfirmationDialog", async () => {
    const onConfirm = vi.fn(() => new Promise<void>(() => {}))
    render(
      <ConfirmationDialog open onOpenChange={() => {}} onConfirm={onConfirm} title="T" description="d" confirmText="Go" />,
    )
    const button = screen.getByRole("button", { name: "Go" })
    await act(async () => {
      fireEvent.click(button)
      fireEvent.click(button)
    })
    expect(onConfirm).toHaveBeenCalledTimes(1)
  })
})
