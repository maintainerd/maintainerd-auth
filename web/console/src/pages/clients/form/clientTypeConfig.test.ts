import { describe, expect, it } from "vitest"
import { CLIENT_AUTH_METHODS } from "@/lib/validations/clientSchema"
import { CLIENT_TYPE_CAPABILITIES } from "./clientTypeConfig"

describe("clientTypeConfig (UIX-228)", () => {
  it("offers only token endpoint auth methods the server accepts", () => {
    const accepted: readonly string[] = CLIENT_AUTH_METHODS
    for (const capability of Object.values(CLIENT_TYPE_CAPABILITIES)) {
      for (const option of capability.authMethodOptions) expect(accepted).toContain(option.value)
      expect(accepted).toContain(capability.defaultAuthMethod)
    }
  })

  it("does not offer the mutual-TLS methods", () => {
    const offered = Object.values(CLIENT_TYPE_CAPABILITIES).flatMap((c) => c.authMethodOptions.map((o) => o.value))
    expect(offered).not.toContain("tls_client_auth")
    expect(offered).not.toContain("self_signed_tls_client_auth")
  })
})
