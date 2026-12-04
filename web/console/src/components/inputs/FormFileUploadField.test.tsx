import { describe, it, expect, vi } from "vitest"
import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { FormFileUploadField } from "./FormFileUploadField"

describe("FormFileUploadField (UIX-017)", () => {
  it("is a labelled file input reachable by keyboard, with its error linked", async () => {
    const onChange = vi.fn()
    render(<FormFileUploadField label="Logo file" description="PNG only." error="Too large" onChange={onChange} />)

    const input = screen.getByLabelText(/Logo file/)
    expect(input).toHaveAttribute("type", "file")
    expect(input).toHaveAttribute("aria-invalid", "true")
    expect(input).toHaveAccessibleDescription("PNG only. Too large")

    await userEvent.tab()
    expect(input).toHaveFocus()

    const file = new File(["x"], "logo.png", { type: "image/png" })
    await userEvent.upload(input as HTMLInputElement, file)
    expect(onChange).toHaveBeenCalledWith(file)
  })
})
