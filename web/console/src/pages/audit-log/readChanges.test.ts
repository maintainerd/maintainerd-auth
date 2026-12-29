import { describe, expect, it } from "vitest"
import { changedName, readChanges, readableValue } from "./readChanges"

describe("readChanges", () => {
  it("puts what changed first and leaves out what the server sets itself", () => {
    const read = readChanges({
      before: { DisplayName: "Ana", Phone: null, CreatedAt: "2026-01-01", ProfileUUID: "1" },
      after: { DisplayName: "Ana R", Phone: null, CreatedAt: "2026-01-02", ProfileUUID: "1", FirstName: "Ana" },
    })
    expect(read?.fields.map(({ label, isSame }) => [label, isSame])).toEqual([["Display name", false], ["First name", false]])
    expect(read?.emptyCount).toBe(1)
  })

  it("is null for an entry that did not record it that way", () => {
    expect(readChanges({ name: "x" })).toBeNull()
    expect(readChanges(null)).toBeNull()
  })
})

describe("changedName", () => {
  it.each([
    [{ after: { DisplayName: "Pinelog", name: "pinelog" } }, "Pinelog"],
    [{ before: { username: "maya" }, after: null }, "maya"],
    ['{"after":{"name":"editor"}}', "editor"],
    [{ after: { enabled: true } }, null],
    [undefined, null],
  ])("reads %j as %j", (changes, name) => {
    expect(changedName(changes)).toBe(name)
  })
})

describe("readableValue", () => {
  it("puts a code in words, and leaves a name as it was typed", () => {
    expect(readableValue("gender", "prefer_not_to_say")).toBe("Prefer not to say")
    expect(readableValue("Name", "my_app")).toBe("my_app")
    expect(readableValue("status", "active")).toBe("active")
  })
})
