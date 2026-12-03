import { render, screen } from "@testing-library/react"
import { describe, expect, it } from "vitest"
import FormSubmitButton from "./FormSubmitButton"

describe("FormSubmitButton (UIX-207)", () => {
  it.each(["Save Changes", "Update Template", "Create tenant", "Send Invite"])(
    "keeps the label %s while busy, with a spinner and aria-busy",
    (label) => {
      render(<FormSubmitButton isSubmitting submitText={label} />)
      const button = screen.getByRole("button", { name: label })
      expect(button).toBeDisabled()
      expect(button).toHaveAttribute("aria-busy", "true")
      expect(button.querySelector("svg")).not.toBeNull()
      expect(button.textContent).not.toMatch(/eing/)
    },
  )

  it("shows submittingText only when the caller passes it", () => {
    render(<FormSubmitButton isSubmitting submitText="Save" submittingText="Saving…" />)
    expect(screen.getByRole("button", { name: "Saving…" })).toBeInTheDocument()
  })

  it("is idle without a spinner when not submitting", () => {
    render(<FormSubmitButton isSubmitting={false} submitText="Save" />)
    const button = screen.getByRole("button", { name: "Save" })
    expect(button).toBeEnabled()
    expect(button).not.toHaveAttribute("aria-busy")
    expect(button.querySelector("svg")).toBeNull()
  })
})
