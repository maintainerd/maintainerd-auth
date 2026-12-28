# PLT-071: The server did not start under an IP address after the package update

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | internal/mfa |

## Problem

Browsers offer passkeys only under a domain name or `localhost`. The new passkey package checks this when it starts, so a server reached by an IP address (`http://192.168.1.20`) or a bare host name stopped with "webauthn init". Trying the product at home or in a test network often looks like that. The integration tests found it while the packages were updated; no release had it.

## Fix

The server starts, writes a warning that passkeys are off, and answers a passkey step with the reason. Everything else works as before.

## Tests

`service_webauthn_config_test.go`; the integration and end-to-end suites run on `127.0.0.1`.
