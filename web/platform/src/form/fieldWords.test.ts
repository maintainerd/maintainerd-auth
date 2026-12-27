import { describe, expect, it } from "vitest"
import { fieldLabel, fieldWords, spellField, spellLeadingField } from "./fieldWords"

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
