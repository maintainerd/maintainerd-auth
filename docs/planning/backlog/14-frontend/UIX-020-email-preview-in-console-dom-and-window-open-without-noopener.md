# UIX-020: The email-template preview injects sanitised HTML into the console's own DOM; the export opens a tab without `noopener`

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security (hardening) |
| Severity | Low |
| Confidence | Confirmed |
| Mode | Console |
| Component | `web/console/src/pages/branding/email-templates/details/components/EmailTemplatePreview.tsx`, `pages/log-monitoring/components/AuthEventListing.tsx`, `services/api/auth-events/index.ts` |
| Standard | OWASP XSS Prevention (sandbox untrusted HTML); `rel=noopener` |
| Found | Frontend audit 2026-12-03 |

## Summary
The only `dangerouslySetInnerHTML` in the console renders an email template body after `DOMPurify.sanitize(…, { USE_PROFILES: { html: true } })`. Script is removed, but `<style>` and inline styles survive, so a template author (any admin with template rights, or a compromised one) can restyle or overlay the console UI around the preview (UI redress). Email HTML also expects to be isolated; in the page it inherits and leaks styles both ways. Separately, the auth-event export opens `window.open(url, "_blank")` without `noopener`.

## Evidence
- `EmailTemplatePreview.tsx:15,29`.
- `AuthEventListing.tsx:34`, `services/api/auth-events/index.ts:20`. Correct pattern already in `lib/identityAccountUrl.ts:40`.

## Impact
Low: needs template-edit rights. But the preview is exactly where untrusted-looking HTML is shown to the most privileged users.

## Recommended fix
1. Render the preview in `<iframe sandbox="" srcdoc={sanitised}>` (no `allow-scripts`, no `allow-same-origin`), sized to content; keep DOMPurify as defence in depth.
2. Use `window.open(url, "_blank", "noopener,noreferrer")` or a download via `fetch` + blob for the export.

Preserves: the preview look (email styles render better in isolation), the export.

## Acceptance criteria
- [ ] A template containing `<style>body{display:none}</style>` does not affect the console.
- [ ] No `window.open` without `noopener` remains.

## Tests to add
- `EmailTemplatePreview.test.tsx`: renders inside a sandboxed iframe.

## Related
UIX-114 (identity hygiene), UIX-001.

## Fix 2026-12-04
- `EmailTemplatePreview`: the sanitised HTML (DOMPurify, kept as defence in depth, whole document) renders in `<iframe sandbox="" srcDoc>` with a fixed 600 px height, not via `dangerouslySetInnerHTML` in the console DOM. With an empty sandbox no script runs and the frame has an opaque origin. Content-height auto-sizing is not possible without relaxing the sandbox, so it scrolls instead.
- Auth-event export: `window.open(url, "_blank", "noopener,noreferrer")`. The dead `exportAuthEvents` service (also a bare `window.open`) is deleted.
- Test: `EmailTemplatePreview.test.tsx` (sandbox attribute, no script/handlers in srcdoc, no template style in the console document).
