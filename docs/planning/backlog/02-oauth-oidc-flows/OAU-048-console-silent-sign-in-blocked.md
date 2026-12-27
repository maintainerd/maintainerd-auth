# OAU-048: The console's silent sign-in is blocked by its own security header

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (hands-on test of v0.2.0 on an empty database, 2026-12-27) |
| Mode | Both |
| Component | `internal/webui` |

## Summary
The console renews its session in a hidden page of the login app. Its Content-Security-Policy had no `frame-src`, so the browser refused that page every time. Each renewal, and each first visit by somebody already signed in, waited five seconds and then went through a visible redirect.

## Acceptance criteria
- [x] The console's policy allows the login app of the same deployment, system host and tenant subdomains, and nothing else.
- [x] Opening the console while signed in at the login app takes no visible step.
