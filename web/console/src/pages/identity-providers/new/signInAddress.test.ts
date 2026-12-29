import { describe, expect, it } from "vitest"
import { signInAddress } from "./signInAddress"

describe("signInAddress", () => {
  it("asks for a sign-in to the application, for an address it registered", () => {
    const url = new URL(signInAddress("https://identity.acme.test/", "cid-1", "https://app.acme.test/callback"))
    expect(url.origin + url.pathname).toBe("https://identity.acme.test/oauth/authorize")
    expect(Object.fromEntries(url.searchParams)).toMatchObject({
      client_id: "cid-1",
      redirect_uri: "https://app.acme.test/callback",
      response_type: "code",
      prompt: "login",
      code_challenge_method: "S256",
      code_challenge: expect.stringMatching(/^[a-z0-9]{43}$/),
    })
  })

  it.each([undefined, "https://identity.acme.test/callback"])("opens our own sign-in page as it is (%s)", (redirectUri) => {
    expect(signInAddress("https://identity.acme.test", "cid-1", redirectUri)).toBe("https://identity.acme.test/login")
  })
})
