# Hands-on test of v0.2.2: what was tested, and what it found

Made on 29 and 30 December 2026 (Manila time) on the code of `main` with the new design (#262) and the fix for closed
accounts (OAU-052). The results of every scenario are in the [test report](../../../releases/v0.2.2/test-report.md).

## How

- **What ran:** the finished program with both web apps, behind nginx with HTTPS, on an empty database. One company
  (Acme) with an administrator and colleagues, a second and a third company, apps on another domain, a mail server, a
  webhook receiver and a CI issuer that stand in for the real ones.
- **How it was driven:** a real browser (Chromium), step by step, as a person would. After each step the page, and
  where it matters the database, is compared with what is expected. A picture of the end of each scenario stays in the
  test workspace, to keep the repository small; the pictures of new screens and of every failure were looked at.
- **In what order:** first every scenario of v0.2.1 on the new design, with its steps brought up to the new pages; then
  the new scenarios; then, after the last fix, all of them again from an empty database. That last pass is the test report.

## New scenarios

| Scenarios | What they check |
|---|---|
| BRN-01 to BRN-06 | A theme with the company's name, color and pictures; the preview; the sign-in page and an email with it; that a theme holds only what it changes; pictures that must be refused |
| STP-01 to STP-04 | A new application, sign-in provider and company step by step, going back, leaving in the middle |
| PGE-01 to PGE-05 | The pages of a user, a role, an application and a log entry; permissions on the page of their API |
| LOK-21 to LOK-23 | Every tab of every kind of record, on a desktop, a tablet and a phone |
| OFF-01 to OFF-15 | [Somebody leaves the company](../2026-12-29-offboarding/log.md): every way of signing in, before and after the account is closed |

The pages of themes are now part of every check that goes through all pages (LOK, ZOM, KBD).

## What it found

| Ticket | Severity | What went wrong, and how to see it | Fix | Proof |
|---|---|---|---|---|
| OAU-052 | Medium, security | Suspend somebody who signed in on a device: introspection still says "active", and the token can be exchanged for a new one | Both ask whether the account and the session are still open | OFF-03, 04, 10, 11, 13 to 15 fail before and pass after; `TestOffboarding` |
| OAU-052 | Medium | Delete an account: the apps are not told | They are told before the identities are deleted | OFF-12 |
| UIX-390 | Medium | The page of a theme on a phone is three times as wide as the screen | The pictures take the width that is there | LOK-03, ZOM-01, ZOM-03; C-BRD-49 |
| UIX-390 | Low | Connect a sign-in provider and press "Try it on the sign-in page": the page has no button for it | The link starts a sign-in to the app that was chosen | STP-03 |
| UIX-390 | Low | Give a role a permission of an API that has none: "All permissions have already been added" | It says that there are none yet, and where to add them | API-04; unit tests |

Found in the tests themselves: test applications took the newest sign-in provider instead of the company's own accounts,
so some browser tests failed depending on which ones ran before them.

## The upgrade

A copy of the database that the test of v0.2.1 left behind (81 tables, eight people, two companies, apps, themes and logs)
was started with v0.2.2 and then with v0.2.1 again (UPG-01 to UPG-03). Only the themes, the email templates and the list
of migrations changed. The [public demo](https://console.auth.maintainerd.dev) was updated the same way on 29 December.

## Run it again

The scripts are in [tools/](tools/), with the paths of the test workspace; `all.sh` runs them in order. `run-final.sh`,
which starts the program with its settings, is not included, because it holds keys.
