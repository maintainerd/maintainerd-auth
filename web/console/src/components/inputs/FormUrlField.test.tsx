import { describe, it, expect } from "vitest"
import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { FormUrlField } from "./FormUrlField"

describe("FormUrlField", () => {
  // type="url" would make the browser block the submit with its own tooltip, so the
  // schema's message and aria-invalid never show (UIX-280).
  it("is a text input with the url keyboard, not type=url", () => {
    render(<FormUrlField label="Issuer URL" />)
    const input = screen.getByLabelText("Issuer URL")
    expect(input).toHaveAttribute("type", "text")
    expect(input).toHaveAttribute("inputmode", "url")
    expect(input).toHaveAttribute("autocomplete", "url")
  })

  it("accepts a non-URL value without native validity errors and shows the schema error", async () => {
    render(<FormUrlField label="Issuer URL" error="Issuer URL must be an absolute URL" />)
    const input = screen.getByLabelText("Issuer URL") as HTMLInputElement
    await userEvent.type(input, "not a url")
    expect(input.validity.valid).toBe(true)
    expect(input).toHaveAttribute("aria-invalid", "true")
    expect(screen.getByText("Issuer URL must be an absolute URL")).toBeInTheDocument()
  })
})
