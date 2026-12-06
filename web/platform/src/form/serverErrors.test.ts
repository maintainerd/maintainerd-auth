import { describe, expect, it, vi } from "vitest"
import { applyServerErrors, hintsFromFieldMap } from "./serverErrors"

type Form = { name: string; displayName: string }

describe("applyServerErrors (UIX-004, UIX-016, UIX-104, UIX-113)", () => {
  it("puts validation details on the mapped fields and ignores unknown keys", () => {
    const setError = vi.fn()
    const placed = applyServerErrors<Form>(
      { message: "Validation failed", fieldErrors: { name: "cannot be blank", other: "x" }, isValidationError: true },
      setError,
      { name: "name" },
      [["validation", "displayName"]],
    )
    expect(placed).toBe(true)
    expect(setError).toHaveBeenCalledTimes(1)
    expect(setError).toHaveBeenCalledWith("name", { type: "server", message: "cannot be blank" }, { shouldFocus: true })
  })

  it("falls back to the first matching hint, with its override copy", () => {
    const setError = vi.fn()
    const placed = applyServerErrors<Form>(
      { message: "Acme tenant already exists", isValidationError: false },
      setError,
      {},
      [["display name", "displayName"], ["already exists", "name", "That name is taken."]],
    )
    expect(placed).toBe(true)
    expect(setError).toHaveBeenCalledWith("name", { type: "server", message: "That name is taken." }, { shouldFocus: true })
  })

  it("reports nothing placed when no field matches", () => {
    const setError = vi.fn()
    expect(applyServerErrors<Form>({ message: "Server exploded", isValidationError: false }, setError, { name: "name" })).toBe(false)
    expect(setError).not.toHaveBeenCalled()
  })

  it("derives hints from both the backend key and the form field name", () => {
    expect(hintsFromFieldMap<Form>({ display_name: "displayName" })).toEqual([
      ["display_name", "displayName"],
      ["displayName", "displayName"],
    ])
  })
})
