# ADR-0001: A client is first-party by its registrable domain, not by a flag

- Status: accepted
- Date: 2026-12-04
- Tickets: TOK-009, ARC-021

## Context

The end-user self-service API (`/account`, `/profiles`, `/mfa`, trusted
devices, data erasure, identity linking) accepts any valid access token for the
subject. A token minted for a third-party OAuth client the user consented to
(say for `openid profile`) must not be able to change the user's email, rotate
their password, revoke their sessions or strip their MFA. Signing in with an app
must never hand that app the account.

Two answers were possible to "which clients may use that surface":

1. A boolean on the client row (`is_system`).
2. The client's domain: is it deployed on this deployment's own site?

## Decision

A client is first-party when its registered domain and every registered
redirect URI share a registrable domain (eTLD+1, from the public suffix list)
with this deployment's public hostname. The answer is never derived from
anything the caller supplies: the domain comes from the stored client record
and the hostname from verified configuration.

- `internal/client/service_client_public.go` (`IsFirstPartyClient`) applies the rule.
- `internal/shared/domain.go` (`SameRegistrableDomain`) compares hosts the way a
  browser decides whether to share a cookie: scheme, port, path, userinfo, case
  and a trailing dot are ignored; an empty or unparseable host, a bare public
  suffix, or a differing IP literal never matches.

## Consequences

- "May this client manage the account?" and "will the browser hand this client
  our session cookie?" are the same question, answered once, so they cannot
  drift apart. An app on another registrable domain cannot receive the cookie
  and must come through OAuth consent like any third party.
- `IsSystem` is deliberately not read. A hand-maintained flag would be a second
  answer that drifts: marking a client on someone else's domain as system
  would silently grant it the account surface.
- The seeded console and hosted-login apps are first-party because they are
  deployed on this domain, not because a column says so.
- This is a web boundary. Native mobile apps hold no cookies, so they are
  third-party by this rule and reach the account surface through consented
  OAuth.
- Multi-label suffixes (`co.uk`, `com.au`, `github.io`) are handled by the
  public suffix list; never replace it with a "last two labels" shortcut.
