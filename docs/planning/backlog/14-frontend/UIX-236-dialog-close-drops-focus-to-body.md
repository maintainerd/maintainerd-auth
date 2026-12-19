# UIX-236: Closing the Add Permission dialog leaves focus on the page body instead of the button that opened it

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-PRM-25) |
| Mode | Both |
| Component | `web/console/src/pages/permissions/components/PermissionListing.tsx:41-56` and `PermissionCreateDialog.tsx` (controlled `Dialog` with no trigger element) |
| Standard | WCAG 2.4.3 Focus Order: closing a dialog returns focus to the control that opened it |
| Found | QA run 2026-12-19, console Services/APIs/Permissions/Policies lane |

## Summary
A keyboard user presses Enter on **New Permission**, then Escape (or Cancel). The dialog closes and `document.activeElement` is `<body>`, so the next Tab starts at the top of the page instead of next to **New Permission**.

## Evidence
- Case C-PRM-25: focus **New Permission**, Enter, Escape; the button is not focused afterwards (`document.activeElement` is `body`).
- The dialog is controlled by `isCreateOpen` state set from the toolbar's `onCreate`, not opened through a `DialogTrigger`, so nothing hands the previously focused element back when it unmounts.

## Impact / failure scenario
Keyboard and screen-reader users lose their place after every dialog on pages built this way and must tab through the header and toolbar again.

## Recommended fix
Remember the opener (`document.activeElement` when the dialog opens) and focus it in `onCloseAutoFocus`, in the shared dialog wrapper so every state-opened dialog gets it.

## Acceptance criteria
- [ ] After Escape or Cancel on the Add Permission dialog, **New Permission** has focus.
- [ ] The same holds for the other dialogs opened from a toolbar button.

## Tests to add
- Console: a listing test that opens and closes the dialog and checks `document.activeElement`.
- Remove the `knownBug('UIX-236', …)` line from the cases that carry it.

## Fix 2026-12-19

`useRestoreFocusAfterDialog`, mounted once in `PrivateLayout`, remembers the control focused before a dialog opens and refocuses it when the last dialog closes with focus lost. The dialog primitive is in `@maintainerd/maintainerd-ui`, which this repository cannot edit, so the fix is one app-level hook rather than a wrapper change.
