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

  it("puts a 409 that names no field on the conflict field (UIX-224)", () => {
    const setError = vi.fn()
    const parsed = { message: "qa-dup role already exist", isValidationError: false, isConflict: true }
    expect(applyServerErrors<Form>(parsed, setError, {}, [["display name", "displayName"]], "name")).toBe(true)
    expect(setError).toHaveBeenCalledWith("name", { type: "server", message: "qa-dup role already exist" }, { shouldFocus: true })
  })

  it("ignores the conflict field when the error is not a 409 or the form has none", () => {
    const setError = vi.fn()
    expect(applyServerErrors<Form>({ message: "boom", isValidationError: false }, setError, {}, [], "name")).toBe(false)
    expect(applyServerErrors<Form>({ message: "dup", isValidationError: false, isConflict: true }, setError, {})).toBe(false)
    expect(setError).not.toHaveBeenCalled()
  })

  it("does not match a hint inside the typed name (UIX-349)", () => {
    const setError = vi.fn()
    const message = "an API named display-name-svc already exists"
    applyServerErrors<Form>({ message, isValidationError: false }, setError, {}, [["display", "displayName"], ["name", "name"]])
    expect(setError).toHaveBeenCalledWith("name", { type: "server", message }, { shouldFocus: true })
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

  it("finds the field when its key was spelled out in the message", () => {
    const setError = vi.fn()
    expect(applyServerErrors<{ body_html: string }>(
      { message: "Body HTML must contain a link", isValidationError: false }, setError, {}, [["body_html", "body_html"]],
    )).toBe(true)
    expect(setError.mock.calls[0][0]).toBe("body_html")
  })
})
