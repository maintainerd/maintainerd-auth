import { describe, it, expect } from "vitest"
import { isApiIdentifier } from "./apiSchema"

describe("isApiIdentifier (UIX-010, ECO-017)", () => {
  it.each(["", "https://api.example.com/billing", "https://api.example.com", "urn:example:billing"])("accepts %j", (v) =>
    expect(isApiIdentifier(v)).toBe(true),
  )
  it.each(["http://api.example.com", "https://api.example.com/#x", " https://api.example.com", "billing", "urn:", "ftp://x"])(
    "refuses %j",
    (v) => expect(isApiIdentifier(v)).toBe(false),
  )
})
