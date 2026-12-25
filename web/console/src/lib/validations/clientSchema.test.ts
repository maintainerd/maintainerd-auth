import { describe, it, expect } from "vitest"
import type { ValidationError } from "yup"
import {
  clientSchema,
  validateRedirectUri,
  isPublicClientType,
  authMethodRequiresSecret,
  CLIENT_AUTH_METHODS,
} from "./clientSchema"

const validBasics = {
  name: "my-client",
  displayName: "My Client App",
  clientType: "spa",
  domain: "app.example.com",
  status: "active",
}

// A valid SPA with the form's create defaults.
const validClient = {
  ...validBasics,
  grantTypes: ["authorization_code", "refresh_token"],
  responseTypes: ["code"],
  tokenEndpointAuthMethod: "none",
  allowedScopes: "",
  requireConsent: true,
  pkceRequired: true,
  allowRegistration: true,
  allowMagicLink: false,
  brandingId: "__none__",
  accessTokenLifetime: 3600,
  refreshTokenLifetime: 604800,
  refreshTokenRotation: false,
  multiResourceRefreshToken: false,
  jwks: "",
  jwksUri: "",
  serviceId: "__none__",
  dpopRequired: false,
  backchannelLogoutUri: "",
  backchannelLogoutSessionRequired: false,
  frontchannelLogoutUri: "",
  requiredAcr: "inherit",
  idTokenAlg: "inherit",
  sessionIdleTimeout: "",
  sessionAbsoluteTimeout: "",
  redirectUris: [{ uri: "" }],
  allowedLogoutUrls: [{ uri: "" }],
  corsAllowedOrigins: [{ uri: "" }],
}

// A valid confidential m2m client on client_credentials.
const validM2m = {
  ...validClient,
  clientType: "m2m",
  grantTypes: ["client_credentials"],
  responseTypes: [],
  tokenEndpointAuthMethod: "client_secret_basic",
  allowedScopes: "api:read",
}

/** The message the form shows for one field (its first failing rule), or undefined. */
async function errorAt(path: string, overrides: Record<string, unknown>, base: Record<string, unknown> = validClient) {
  try {
    await clientSchema.validateAt(path, { ...base, ...overrides })
    return undefined
  } catch (error) {
    return (error as ValidationError).message
  }
}

describe("clientSchema basics", () => {
  it("accepts a valid client", async () => {
    await expect(clientSchema.validate(validClient)).resolves.toBeTruthy()
    await expect(clientSchema.validate(validM2m)).resolves.toBeTruthy()
  })

  it("requires a slug-shaped name", async () => {
    for (const name of ["My Client", "UPPER", "has space", "dot.name"]) {
      await expect(clientSchema.validate({ ...validClient, name })).rejects.toThrow(/lowercase/i)
    }
  })

  // The domain becomes the token issuer and is compared in the private_key_jwt
  // audience check, so free text there is load-bearing. Backend allows 253 and
  // requires a host shape.
  it("validates the domain as a host or https URL, up to 253 chars", async () => {
    for (const domain of ["app.example.com", "https://app.example.com", "localhost:3000"]) {
      await expect(clientSchema.validate({ ...validClient, domain })).resolves.toBeTruthy()
    }
    await expect(clientSchema.validate({ ...validClient, domain: "has space" })).rejects.toThrow(
      /hostname or an https URL/i,
    )
    await expect(
      clientSchema.validate({ ...validClient, domain: "a".repeat(254) }),
    ).rejects.toThrow(/not exceed 253/i)
  })

  it.each([
    ["name", "my", "my-app", /at least 3/i],
    ["name", "a".repeat(51), "a".repeat(50), /not exceed 50/i],
    ["name", "", "abc", /name is required/i],
    ["displayName", "", "My Client App", /display name is required/i],
    ["displayName", "        ", "  My Client App  ", /display name is required/i], // TEN-028
    ["displayName", "Short", "Long enough", /at least 8/i],
    ["displayName", "a".repeat(201), "a".repeat(200), /not exceed 200/i],
    ["domain", "ab", "", /at least 3/i],
  ])("checks the %s length rule (%j invalid, %j valid)", async (path, invalid, valid, message) => {
    expect(await errorAt(path, { [path]: valid })).toBeUndefined()
    expect(await errorAt(path, { [path]: invalid })).toMatch(message)
  })

  it("rejects an unknown client type and status", async () => {
    await expect(clientSchema.validate({ ...validClient, clientType: "public" })).rejects.toThrow()
    await expect(clientSchema.validate({ ...validClient, status: "draft" })).rejects.toThrow()
  })
})

describe("client auth method helpers", () => {
  it("treats only spa and mobile as public", () => {
    expect(isPublicClientType("spa")).toBe(true)
    expect(isPublicClientType("mobile")).toBe(true)
    expect(isPublicClientType("traditional")).toBe(false)
    expect(isPublicClientType("m2m")).toBe(false)
    // Unknown must not be treated as public — that is the permissive direction.
    expect(isPublicClientType(undefined)).toBe(false)
    expect(isPublicClientType("")).toBe(false)
  })

  it("knows which methods need a secret", () => {
    expect(authMethodRequiresSecret("client_secret_basic")).toBe(true)
    expect(authMethodRequiresSecret("client_secret_post")).toBe(true)
    expect(authMethodRequiresSecret("client_secret_jwt")).toBe(true)
    expect(authMethodRequiresSecret("none")).toBe(false)
    expect(authMethodRequiresSecret("private_key_jwt")).toBe(false)
  })

  // The backend refuses these at write time because no certificate-binding path
  // exists, so offering them would only produce a client that cannot authenticate.
  it("does not offer the unimplemented mTLS methods", () => {
    expect(CLIENT_AUTH_METHODS).not.toContain("tls_client_auth")
    expect(CLIENT_AUTH_METHODS).not.toContain("self_signed_tls_client_auth")
  })
})

// Mirrors ValidateClientOAuthMatrix and the DB CHECK constraints. These
// combinations are individually legal and jointly unsafe or unusable. One test
// per rule, each with a passing and a failing value.
describe("clientSchema OAuth rules", () => {
  it("refuses authorization_code on m2m: there is no user to authorize", async () => {
    expect(await errorAt("grantTypes", {}, validM2m)).toBeUndefined()
    expect(await errorAt("grantTypes", { grantTypes: ["authorization_code"] }, validM2m)).toMatch(/no user to authorize/i)
  })

  it("refuses client_credentials on a public client", async () => {
    expect(await errorAt("grantTypes", { grantTypes: ["authorization_code"] })).toBeUndefined()
    expect(await errorAt("grantTypes", { grantTypes: ["client_credentials"], allowedScopes: "api:read" })).toMatch(
      /not valid for a public client/i,
    )
  })

  // The exploit: client_id is public, so "no credential" means anyone can mint tokens.
  it("refuses client_credentials with auth method none", async () => {
    expect(await errorAt("grantTypes", {}, validM2m)).toBeUndefined()
    expect(await errorAt("grantTypes", { tokenEndpointAuthMethod: "none" }, validM2m)).toMatch(/would let anyone/i)
  })

  it("requires at least one grant type", async () => {
    expect(await errorAt("grantTypes", { grantTypes: ["refresh_token"] })).toBeUndefined()
    expect(await errorAt("grantTypes", { grantTypes: [] })).toMatch(/at least one grant type/i)
  })

  it("requires a response type when the client type uses them", async () => {
    expect(await errorAt("responseTypes", { responseTypes: [] }, validM2m)).toBeUndefined()
    expect(await errorAt("responseTypes", { responseTypes: [] })).toMatch(/at least one response type/i)
  })

  it("requires an auth method", async () => {
    expect(await errorAt("tokenEndpointAuthMethod", {})).toBeUndefined()
    expect(await errorAt("tokenEndpointAuthMethod", { tokenEndpointAuthMethod: "" })).toMatch(/is required/i)
  })

  it("refuses none on a confidential client", async () => {
    for (const base of [validM2m, { ...validClient, clientType: "traditional" }]) {
      expect(await errorAt("tokenEndpointAuthMethod", { tokenEndpointAuthMethod: "client_secret_post" }, base)).toBeUndefined()
      expect(await errorAt("tokenEndpointAuthMethod", { tokenEndpointAuthMethod: "none" }, base)).toMatch(/only public clients/i)
    }
  })

  it("refuses a secret-based method on a public client", async () => {
    expect(await errorAt("tokenEndpointAuthMethod", { tokenEndpointAuthMethod: "none" })).toBeUndefined()
    expect(await errorAt("tokenEndpointAuthMethod", { tokenEndpointAuthMethod: "client_secret_basic" })).toMatch(
      /cannot keep a secret/i,
    )
  })

  it("requires explicit scopes for client_credentials", async () => {
    expect(await errorAt("allowedScopes", { allowedScopes: "" })).toBeUndefined()
    expect(await errorAt("allowedScopes", { allowedScopes: " , " }, validM2m)).toMatch(/declare its allowed scopes/i)
  })

  // UIX-010 / ECO-019: wildcard scopes are refused like the server does.
  it.each(["*", "*:*", "api:read *"])("refuses the wildcard scope in %j", async (allowedScopes) => {
    expect(await errorAt("allowedScopes", { allowedScopes }, validM2m)).toMatch(/wildcard scope/)
  })
  it("keeps a scope that merely contains * among other characters", async () => {
    expect(await errorAt("allowedScopes", { allowedScopes: "api:*, api:read" }, validM2m)).toBeUndefined()
  })
})

describe("clientSchema token and session rules", () => {
  it("requires a positive access token lifetime", async () => {
    expect(await errorAt("accessTokenLifetime", { accessTokenLifetime: 1 })).toBeUndefined()
    expect(await errorAt("accessTokenLifetime", { accessTokenLifetime: -5 })).toMatch(/greater than 0/i)
  })

  it("requires a positive refresh token lifetime", async () => {
    expect(await errorAt("refreshTokenLifetime", { accessTokenLifetime: -10, refreshTokenLifetime: 1 })).toBeUndefined()
    expect(await errorAt("refreshTokenLifetime", { accessTokenLifetime: -10, refreshTokenLifetime: -1 })).toMatch(
      /greater than 0/i,
    )
  })

  // Mirrors chk_clients_token_ttl_order — a refresh token shorter than the access
  // token can never be used.
  it("requires the refresh token to outlive the access token", async () => {
    expect(await errorAt("refreshTokenLifetime", { refreshTokenLifetime: 3600 })).toBeUndefined()
    expect(await errorAt("refreshTokenLifetime", { refreshTokenLifetime: 60 })).toMatch(/greater than or equal/i)
  })

  it.each([
    ["sessionIdleTimeout", /idle timeout must be a number/i],
    ["sessionAbsoluteTimeout", /absolute timeout must be a number/i],
  ])("requires %s to be blank or a number of seconds", async (path, message) => {
    expect(await errorAt(path, { [path]: "" })).toBeUndefined()
    expect(await errorAt(path, { [path]: "900" })).toBeUndefined()
    expect(await errorAt(path, { [path]: "soon" })).toMatch(message)
  })

  // Mirrors chk_clients_session_timeout_order.
  it("requires the absolute session timeout to outlive the idle timeout", async () => {
    expect(await errorAt("sessionAbsoluteTimeout", { sessionIdleTimeout: "600", sessionAbsoluteTimeout: "3600" })).toBeUndefined()
    expect(await errorAt("sessionAbsoluteTimeout", { sessionIdleTimeout: "3600", sessionAbsoluteTimeout: "600" })).toMatch(
      /greater than or equal/i,
    )
  })

  it("requires an endpoint when back-channel logout session is required", async () => {
    expect(
      await errorAt("backchannelLogoutSessionRequired", {
        backchannelLogoutSessionRequired: true,
        backchannelLogoutUri: "https://app.example.com/logout",
      }),
    ).toBeUndefined()
    expect(await errorAt("backchannelLogoutSessionRequired", { backchannelLogoutSessionRequired: true })).toMatch(
      /needs a back-channel logout URI/i,
    )
  })

  it("checks redirect URIs for client types that have them, skipping blank rows", async () => {
    const uris = (...list: string[]) => list.map((uri) => ({ uri }))
    expect(await errorAt("redirectUris", { redirectUris: uris("https://app.example.com/cb", "") })).toBeUndefined()
    expect(await errorAt("redirectUris", { redirectUris: uris("http://app.example.com/cb") })).toMatch(/must use https/i)
    // m2m has no redirect URIs, so a stale value is not checked.
    expect(await errorAt("redirectUris", { redirectUris: uris("http://app.example.com/cb") }, validM2m)).toBeUndefined()
  })
})

// Mirrors ValidateRegisteredRedirectURI. The rules differ per client type because
// a native app legitimately receives the response on a private-use scheme.
describe("validateRedirectUri", () => {
  it("accepts https for any client type", () => {
    for (const t of ["traditional", "spa", "mobile", "m2m"]) {
      expect(validateRedirectUri(t, "https://app.example.com/cb")).toBeNull()
    }
  })

  it("accepts http only on loopback", () => {
    expect(validateRedirectUri("spa", "http://127.0.0.1:3000/cb")).toBeNull()
    expect(validateRedirectUri("spa", "http://app.example.com/cb")).toMatch(/must use https/i)
  })

  it("rejects a fragment, credentials and relative URIs", () => {
    expect(validateRedirectUri("spa", "https://app.example.com/cb#x")).toMatch(/fragment/i)
    expect(validateRedirectUri("spa", "https://u:p@app.example.com/cb")).toMatch(/credentials/i)
    expect(validateRedirectUri("spa", "/callback")).toMatch(/absolute/i)
  })

  it("rejects code-executing schemes", () => {
    expect(validateRedirectUri("spa", "javascript:alert(1)")).toMatch(/javascript/i)
    expect(validateRedirectUri("spa", "data:text/html,x")).toMatch(/data:/i)
  })

  it("allows a reverse-domain custom scheme only for mobile", () => {
    expect(validateRedirectUri("mobile", "com.example.app:/oauth")).toBeNull()
    expect(validateRedirectUri("spa", "com.example.app:/oauth")).toMatch(/only allowed for mobile/i)
    // RFC 8252 §7.1 — a bare scheme can collide with another app's.
    expect(validateRedirectUri("mobile", "myapp:/oauth")).toMatch(/reverse-domain/i)
  })

  it("requires a value", () => {
    expect(validateRedirectUri("spa", "  ")).toMatch(/required/i)
  })
})

// Mirrors validateAdvancedClientConfig and the private_key_jwt arm of the matrix.
// The server refuses these writes, so catching them here saves a round trip — and a
// client that looked saved but could never authenticate.
describe("client keys", () => {
  const base = {
    ...validClient,
    clientType: "traditional",
    tokenEndpointAuthMethod: "private_key_jwt",
  }
  const publicJwks = JSON.stringify({
    keys: [{ kty: "RSA", kid: "a", n: "0vx7", e: "AQAB" }],
  })
  const jwksError = (overrides: Record<string, unknown>) => errorAt("jwks", overrides, base)
  const jwksUriError = (jwksUri: string) => errorAt("jwksUri", { jwksUri }, base)

  it("accepts either a JWKS URL or an inline JWK Set", async () => {
    await expect(clientSchema.validate({ ...base, jwksUri: "https://app.example.com/jwks.json" })).resolves.toBeTruthy()
    await expect(clientSchema.validate({ ...base, jwks: publicJwks })).resolves.toBeTruthy()
  })

  // RFC 7591 §2 — with both set, which source verifies an assertion depends on
  // lookup order rather than intent. Reported once, on the JWK Set.
  it("rejects both key sources at once", async () => {
    const both = { jwks: publicJwks, jwksUri: "https://app.example.com/jwks.json" }
    expect(await jwksError(both)).toMatch(/not both/i)
    expect(await errorAt("jwksUri", { ...both, jwksUri: "/relative" }, base)).toBeUndefined()
  })

  it("requires keys for private_key_jwt and not for other auth methods", async () => {
    expect(await jwksError({})).toMatch(/public keys/i)
    expect(await errorAt("jwks", {})).toBeUndefined()
  })

  it("validates the JWK Set shape", async () => {
    expect(await jwksError({ jwks: "{not json" })).toMatch(/valid JSON/i)
    expect(await jwksError({ jwks: "[]" })).toMatch(/"keys" array/i)
    expect(await jwksError({ jwks: '{"keys":[]}' })).toMatch(/non-empty/i)
    expect(await jwksError({ jwks: '{"keys":["k"]}' })).toMatch(/must be a JWK object/i)
    expect(await jwksError({ jwks: '{"keys":[{"kid":"a"}]}' })).toMatch(/"kty"/i)
  })

  // A JWK Set is the client's PUBLIC keys. A private component means the operator is
  // handing us the signing key — a credential leak, and never needed to verify.
  it("rejects a private key component", async () => {
    for (const component of ["d", "p", "q", "dp", "dq", "qi", "k"]) {
      const jwks = JSON.stringify({ keys: [{ kty: "RSA", n: "0vx7", e: "AQAB", [component]: "x" }] })
      expect(await jwksError({ jwks })).toMatch(/private key component/i)
    }
  })

  // The keys served from this URL decide whether an assertion is accepted, so the
  // fetch has to be authenticated and tamper-proof.
  it("requires the JWKS URL to be absolute https with no fragment, up to 2048 chars", async () => {
    expect(await jwksUriError("https://app.example.com/jwks.json")).toBeUndefined()
    expect(await jwksUriError("http://app.example.com/jwks.json")).toMatch(/https/i)
    expect(await jwksUriError("/jwks.json")).toMatch(/absolute/i)
    expect(await jwksUriError("https://app.example.com/jwks.json#k")).toMatch(/fragment/i)
    expect(await jwksUriError(`https://app.example.com/${"a".repeat(2048)}`)).toMatch(/at most 2048/i)
  })
})
