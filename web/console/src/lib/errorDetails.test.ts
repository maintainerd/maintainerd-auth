import { describe, expect, it } from "vitest"
import { flattenDetails } from "./errorDetails"

describe("flattenDetails (UIX-244)", () => {
  it("returns each leaf message with its key path", () => {
    expect(flattenDetails({ name: "bad", document: { statement: { 0: { action: ["no spaces"] } } } })).toEqual([
      { path: ["name"], message: "bad" },
      { path: ["document", "statement", "0", "action", "0"], message: "no spaces" },
    ])
  })
})
