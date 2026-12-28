import { describe, expect, it } from "vitest"
import { sentencesOfDetails, fieldLabel, fieldWords, spellField, spellLeadingField } from "./fieldWords"

describe("field names in server messages", () => {
  it("reads keys as words, with the usual abbreviations", () => {
    expect(fieldWords("redirect_uris")).toBe("redirect URIs")
    expect(fieldLabel("display_name")).toBe("Display name")
    expect(fieldLabel("url")).toBe("URL")
  })
  it("replaces the raw key and nothing else", () => {
    expect(spellField("issuer_url must be https", "issuer_url")).toBe("Issuer URL must be https")
    expect(spellField("Use issuer_url with client_credentials", "issuer_url")).toBe("Use issuer URL with client_credentials")
    expect(spellField("name is taken", "name")).toBe("name is taken")
  })
  it("does so for a message without details", () => {
    expect(spellLeadingField("issuer_url is not reachable")).toBe("Issuer URL is not reachable")
    expect(spellLeadingField("client is not active")).toBe("client is not active")
  })
})

describe("sentencesOfDetails", () => {
  it("names the field unless the message already does", () => {
    expect(sentencesOfDetails({ email: "must be a valid email address" })).toBe("Email must be a valid email address")
    expect(sentencesOfDetails({ client_id: "client_id is required", name: "Name is too long" })).toBe("Client ID is required. Name is too long")
  })

  it("reads the validation library's own words", () => {
    expect(sentencesOfDetails({ email: "the length must be between 3 and 254" })).toBe("Email length must be between 3 and 254")
  })

  it("has nothing to say without fields", () => {
    for (const details of [undefined, null, "text", ["a"], {}, { email: "", nested: {} }]) expect(sentencesOfDetails(details)).toBeUndefined()
  })
})
