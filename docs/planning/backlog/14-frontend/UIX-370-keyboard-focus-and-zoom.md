# UIX-370: Keyboard and zoom: lost focus, no way past the menu, labels that tick the wrong box

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | `web/platform/src/styles/controls.css`, `web/platform/src/components/SkipLink.tsx`, the token, MFA and theme forms |

## Summary
Both apps were used with the keyboard alone (2,700 Tab stops on 101 pages, 50 dialogs) and at 200 % and 400 % zoom (242 views):

1. **A label ticked a box in another list.** On the token settings the claims of the ID token and of the access token had the same ids, so a click on "Roles" in the second list changed the first. The same ids were shared by "Recovery codes" (a method and a number) on the MFA page and by the console and login logo fields of a theme.
2. A focused tab, a tab panel and a method on the two-factor page showed nothing, or a tint that is hard to see (WCAG 2.4.7).
3. There was no way past the menu: 17 stops before every page (WCAG 2.4.1).
4. At 400 % (WCAG 1.4.10) the search button was covered by Create, event names ran into their switch, and buttons of four pages stuck out.

## Fix
Own ids; one ring for tabs, panels and rows, in the tenant's color also in the menu; a "Skip to content" link as the first stop in both apps; the narrow layouts wrap.

## Proof
`SkipLink.test.tsx`; by hand: `tools/scripts/kb.mjs` (every stop has a name and a visible ring), `ids.mjs` (no id twice, no label or description that points nowhere), `foc.mjs` (focus goes into each dialog, stays, comes back, Escape closes), `zoom.mjs`.
