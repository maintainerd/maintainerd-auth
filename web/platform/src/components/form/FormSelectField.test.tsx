import { useState } from "react"
import { render, screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeAll, describe, expect, it } from "vitest"
import { FormSelectField } from "./FormSelectField"

const OPTIONS = [
  { value: "active", label: "Active" },
  { value: "inactive", label: "Inactive" },
]

function Harness() {
  const [value, setValue] = useState("active")
  return (
    <>
      <FormSelectField label="Status" options={OPTIONS} value={value} onValueChange={setValue} />
      <input aria-label="Next field" />
    </>
  )
}

describe("FormSelectField (UIX-221)", () => {
  // jsdom lacks the pointer-capture and scroll APIs Radix Select calls on open.
  beforeAll(() => {
    Element.prototype.hasPointerCapture ??= () => false
    Element.prototype.setPointerCapture ??= () => {}
    Element.prototype.releasePointerCapture ??= () => {}
    Element.prototype.scrollIntoView ??= () => {}
  })

  it("keeps focus on the trigger after a keyboard selection, and Tab moves on", async () => {
    const user = userEvent.setup()
    render(<Harness />)
    const trigger = screen.getByRole("combobox", { name: "Status" })
    trigger.focus()
    await user.keyboard("{Enter}{ArrowDown}{Enter}")
    expect(trigger).toHaveTextContent("Inactive")
    expect(trigger).toHaveFocus()
    await user.tab()
    expect(screen.getByLabelText("Next field")).toHaveFocus()
  })

  it("shows the placeholder while the value is empty", () => {
    render(<FormSelectField label="Status" options={OPTIONS} value="" placeholder="Pick one" />)
    expect(screen.getByRole("combobox", { name: "Status" })).toHaveTextContent("Pick one")
  })

  it("shows a value set from outside (form reset or hydration)", () => {
    const { rerender } = render(<FormSelectField label="Status" options={OPTIONS} value="" placeholder="Pick one" />)
    rerender(<FormSelectField label="Status" options={OPTIONS} value="inactive" placeholder="Pick one" />)
    expect(screen.getByRole("combobox", { name: "Status" })).toHaveTextContent("Inactive")
  })

  // UIX-273: axe's scrollable-region-focusable needs the scroll container to be a focus stop.
  it("makes the open list's scrolling viewport keyboard-focusable and named", async () => {
    const user = userEvent.setup()
    render(<Harness />)
    await user.click(screen.getByRole("combobox", { name: "Status" }))

    const viewport = await screen.findByRole("group", { name: "Status" })
    expect(viewport).toHaveAttribute("data-radix-select-viewport")
    expect(viewport).toHaveAttribute("tabindex", "0")
    expect(screen.getByRole("option", { name: "Active" })).toBeInTheDocument()
  })
})

describe("FormSelectField open list accessibility (UIX-317)", () => {
  beforeAll(() => {
    Element.prototype.hasPointerCapture ??= () => false
    Element.prototype.setPointerCapture ??= () => {}
    Element.prototype.releasePointerCapture ??= () => {}
    Element.prototype.scrollIntoView ??= () => {}
  })

  it("makes what the open list hides inert and its viewport focusable, and undoes both on close", async () => {
    const user = userEvent.setup()
    const { container } = render(<Harness />)
    const trigger = screen.getByRole("combobox", { name: "Status" })
    trigger.focus()
    await user.keyboard("{Enter}")
    await screen.findByRole("option", { name: "Inactive" })

    await waitFor(() => expect(container).toHaveAttribute("inert"))
    expect(document.querySelector("[data-radix-select-viewport]")).toHaveAttribute("tabindex", "0")

    await user.keyboard("{Escape}")
    await waitFor(() => expect(container).not.toHaveAttribute("inert"))
    expect(trigger).toHaveFocus()
  })
})
