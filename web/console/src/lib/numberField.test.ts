import { describe, it, expect, vi } from "vitest"
import { numberFieldProps, numberInputText, parseNumberInput } from "./numberField"

describe("numberField", () => {
  it("parses typed text and keeps an empty box empty", () => {
    expect(parseNumberInput("12")).toBe(12)
    expect(parseNumberInput("0")).toBe(0)
    expect(parseNumberInput("")).toBeUndefined()
    expect(parseNumberInput("   ")).toBeUndefined()
    expect(parseNumberInput("abc")).toBeUndefined()
  })

  it("shows an empty box for no value", () => {
    expect(numberInputText(undefined)).toBe("")
    expect(numberInputText(null)).toBe("")
    expect(numberInputText(Number.NaN)).toBe("")
    expect(numberInputText(0)).toBe("0")
  })

  it("builds value/onChange props", () => {
    const set = vi.fn()
    const props = numberFieldProps(7, set)
    expect(props.value).toBe("7")
    props.onChange({ target: { value: "" } } as never)
    expect(set).toHaveBeenCalledWith(undefined)
    props.onChange({ target: { value: "9" } } as never)
    expect(set).toHaveBeenCalledWith(9)
  })
})
