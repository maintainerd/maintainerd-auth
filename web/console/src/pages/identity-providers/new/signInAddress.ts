/**
 * The sign-in page as people of an application see it: with that application's
 * providers. It lists them only for a sign-in that an application asked for, so
 * this asks for one, for an address the application registered (UIX-390).
 * Our own sign-in page is opened as it is.
 */
export function signInAddress(identityUrl: string, clientId: string, redirectUri?: string): string {
  const base = identityUrl.replace(/\/$/, "")
  if (!redirectUri || new URL(redirectUri).origin === new URL(base).origin) return `${base}/login`
  // Nobody redeems the code, so nobody needs to know what the challenge is of.
  const random = Array.from(crypto.getRandomValues(new Uint8Array(43)), (byte) => (byte % 36).toString(36)).join("")
  return `${base}/oauth/authorize?${new URLSearchParams({
    response_type: "code",
    client_id: clientId,
    redirect_uri: redirectUri,
    scope: "openid",
    state: "try",
    prompt: "login",
    code_challenge: random,
    code_challenge_method: "S256",
  })}`
}
