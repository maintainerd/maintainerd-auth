import { describe, it, expect } from "vitest"
import { smsProviderOptions } from "./smsProviders"

const values = (allowed?: string[], current?: string) => smsProviderOptions(allowed, current).map((o) => o.value)

describe("smsProviderOptions (UIX-010, PLT-006)", () => {
  it("offers exactly what the backend accepts", () => {
    expect(values(["twilio", "sns", "vonage"])).toEqual(["twilio", "sns", "vonage"])
    expect(values(["twilio", "sns", "vonage", "log"])).toContain("log")
  })
  it("never offers log when the backend did not say", () => {
    expect(values(undefined)).not.toContain("log")
  })
  it("keeps the saved provider visible", () => {
    expect(values(["twilio"], "log")).toEqual(["twilio", "log"])
  })
})
