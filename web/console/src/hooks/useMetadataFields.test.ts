import { describe, it, expect } from "vitest"
import { act, renderHook } from "@testing-library/react"
import { useMetadataFields } from "./useMetadataFields"

type Hook = { current: ReturnType<typeof useMetadataFields> }

function addField(result: Hook, key: string, value: string) {
  act(() => result.current.addCustomField())
  const field = result.current.customFields[result.current.customFields.length - 1]
  act(() => result.current.updateCustomField(field.id, key, value))
}

function edit(result: Hook, key: string, change: { key?: string; value?: string }) {
  const field = result.current.customFields.find((f) => f.key === key)!
  act(() => result.current.updateCustomField(field.id, change.key ?? field.key, change.value ?? field.value))
}

const loaded = (metadata: Record<string, unknown>) => {
  const { result } = renderHook(() => useMetadataFields())
  act(() => result.current.resetFields(metadata))
  return result
}

describe("useMetadataFields", () => {
  it("takes letters, numbers, dots, hyphens and underscores in a new key, and names any other", () => {
    const { result } = renderHook(() => useMetadataFields())
    addField(result, "Employee_ID.v-2", "42")
    expect(result.current.metadataError).toBe("")
    expect(result.current.buildPayload()).toEqual({ "Employee_ID.v-2": "42" })

    addField(result, "a b", "x")
    expect(result.current.metadataError).toMatch(/"a b".*letters/)
  })

  it("says that a key is too long instead of cutting it", () => {
    const { result } = renderHook(() => useMetadataFields())
    addField(result, "a".repeat(51), "x")
    expect(result.current.customFields[0].key).toHaveLength(51)
    expect(result.current.metadataError).toMatch(/^"a{40}…" .*must not exceed 50 characters/)
  })

  it("flags reserved keys with the configured message, in any case", () => {
    const { result } = renderHook(() =>
      useMetadataFields({ reservedKeys: new Set(["grant_types"]), reservedKeysMessage: "Move standard client configuration to its own controls" }),
    )
    addField(result, "Grant_Types", "authorization_code")
    expect(result.current.metadataError).toBe("Move standard client configuration to its own controls: Grant_Types")
  })

  it("refuses the names that would be lost on the way", () => {
    const { result } = renderHook(() => useMetadataFields())
    addField(result, "constructor", "x")
    expect(result.current.metadataError).toBe("Reserved keys: constructor")
  })

  it("flags duplicate keys", () => {
    const { result } = renderHook(() => useMetadataFields())
    addField(result, "team", "a")
    addField(result, "team", "b")
    expect(result.current.metadataError).toBe("Duplicate keys: team")
    expect(result.current.metadataSaveError()).toBe("Duplicate keys: team")
  })

  it("reports a row with one half missing on save, and ignores an empty one", () => {
    const { result } = renderHook(() => useMetadataFields())
    addField(result, "", "")
    expect(result.current.metadataSaveError()).toBe("")
    expect(result.current.buildPayload()).toEqual({})

    addField(result, "team", " ")
    expect(result.current.metadataError).toBe("")
    expect(result.current.metadataSaveError()).toMatch(/"team" has no value/)
    edit(result, "team", { key: "", value: "core" })
    expect(result.current.metadataSaveError()).toMatch(/"core" has no key/)
  })

  // UIX-369: what the API stored is not this form's to rewrite.
  it("gives untouched values back exactly as they came", () => {
    const stored = { level: 5, vip: true, address: { country: "PH" }, tags: ["a"], nothing: null, blank: "", employee_id: "E 1 ", "odd key!": "x", ["k".repeat(80)]: "long" }
    const result = loaded(stored)
    expect(result.current.metadataSaveError()).toBe("")
    expect(result.current.isMetadataChanged).toBe(false)
    expect(result.current.buildPayload()).toEqual(stored)
    addField(result, "team", "core")
    expect(result.current.isMetadataChanged).toBe(true)
    expect(result.current.buildPayload()).toEqual({ ...stored, team: "core" })
  })

  it("keeps the kind of an edited value, unless it became text", () => {
    const result = loaded({ level: 5, address: { country: "PH" }, name: "5", vip: true })
    edit(result, "level", { value: "6" })
    edit(result, "address", { value: '{"country":"JP"}' })
    edit(result, "name", { value: "7" })
    edit(result, "vip", { value: "maybe" })
    expect(result.current.buildPayload()).toEqual({ level: 6, address: { country: "JP" }, name: "7", vip: "maybe" })
  })

  it("removes the last field with an empty object", () => {
    const result = loaded({ team: "core" })
    act(() => result.current.removeCustomField(result.current.customFields[0].id))
    expect(result.current.isMetadataChanged).toBe(true)
    expect(result.current.buildPayload()).toEqual({})
    act(() => result.current.resetFields(null))
    expect(result.current.isMetadataChanged).toBe(false)
  })
})
