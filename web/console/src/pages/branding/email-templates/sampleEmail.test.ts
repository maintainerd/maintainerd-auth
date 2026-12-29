import { describe, expect, it } from "vitest"
import { fillWithSamples } from "./sampleEmail"

describe("fillWithSamples", () => {
  it("fills the values it is given, then its own samples", () => {
    expect(fillWithSamples("{{.Organization}} {{ .OTP }} {{.InviteURL}}", { Organization: "Acme" })).toBe("Acme 482 915 #")
  })

  it("keeps the logo part only when there is a logo", () => {
    const template = '{{if .LogoURL}}<img src="{{.LogoURL}}">{{end}}Hi'
    expect(fillWithSamples(template, { LogoURL: "" })).toBe("Hi")
    expect(fillWithSamples(template, { LogoURL: "https://a.test/l.png" })).toBe('<img src="https://a.test/l.png">Hi')
  })

  it("takes the other part of a condition", () => {
    expect(fillWithSamples("{{if .X}}a{{else}}b{{end}}", {})).toBe("b")
  })

  it("leaves what it does not know as it was written", () => {
    expect(fillWithSamples("{{.Unknown}} {{range .Items}}", {})).toBe("{{.Unknown}} {{range .Items}}")
  })
})
