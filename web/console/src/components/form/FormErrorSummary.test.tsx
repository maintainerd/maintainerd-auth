import { describe, expect, it } from "vitest"
import { render, screen } from "@testing-library/react"
import type { FieldErrors } from "react-hook-form"
import { FormErrorSummary } from "./FormErrorSummary"

describe("FormErrorSummary (UIX-017)", () => {
  it("renders nothing while the form is valid", () => {
    const { container } = render(<FormErrorSummary errors={{}} />)
    expect(container).toBeEmptyDOMElement()
  })

  it("announces how many fields need attention as one alert", () => {
    render(
      <FormErrorSummary
        errors={{
          name: { type: "server", message: "Name already exists" },
          display_name: { type: "required", message: "Display name is required" },
        }}
      />,
    )
    expect(screen.getByRole("alert")).toHaveTextContent("2 fields need attention")
  })

  it("counts nested and array field errors", () => {
    render(
      <FormErrorSummary
        errors={{ uris: [{ uri: { type: "required", message: "URI is required" } }], a: { type: "x", message: "m" } } as FieldErrors<{ uris: { uri: string }[]; a: string }>}
      />,
    )
    expect(screen.getByRole("alert")).toHaveTextContent("2 fields need attention")
  })
})
