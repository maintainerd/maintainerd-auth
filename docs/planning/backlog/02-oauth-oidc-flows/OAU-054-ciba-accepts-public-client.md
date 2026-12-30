# OAU-054: CIBA accepts a client that cannot authenticate, and sends uncapped approval mail

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (attack run on a test copy, 2026-12-31) |
| Mode | Both |
| Component | internal/oauth (service_ciba.go, repository_ciba_request.go), internal/client (client_matrix.go) |
| Standard | CIBA Core §7.1 (client authentication), CWE-620, CWE-799 |

## Problem

The CIBA backchannel (`POST /oauth/ciba`) authenticated the client but did not
require it to be a client that *can* authenticate. A public client (auth method
`none`), whose client_id is public, could start a request naming any user by
`login_hint`: the server emailed that user an approval prompt and answered
differently for a known vs unknown address. That is an unauthenticated mail
flood and a user-enumeration oracle.

## Change

A public/no-secret client is refused at CIBA initiation, and the client matrix
refuses the `ciba` grant for a public client at registration. Initiation also
caps how many unanswered approvals one user may be sent within the request TTL,
and an inactive user is not mailed.

## Proof

`TestOAuthCIBAService_Initiate`, `OAuthCIBAService_Initiate` (public client refused).
