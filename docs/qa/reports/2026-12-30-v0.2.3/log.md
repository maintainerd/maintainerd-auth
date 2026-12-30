# Hands-on test of v0.2.3: what was tested, and what it found

Made on 30 December 2026 (Manila time) on the build that became v0.2.3. The results of every scenario are in the
[test report](../../../releases/v0.2.3/test-report.md).

## How

As for [v0.2.2](../2026-12-29-v0.2.2/log.md#how): the finished program behind nginx with HTTPS, on an empty database, driven
step by step in a real browser, with local stand-ins for the mail server, a webhook receiver and a CI issuer. After the last
fix all scenarios ran on the final build.

## New scenarios

| Scenarios | What they check |
|---|---|
| NDV-01 to NDV-04 | The email about a new device: when it comes, what it says, when it must not come, and the switch |
| SIZ-01 to SIZ-06 | One size for tabs and titles, nothing cut that has room, fields on a touch screen, a narrow window, names on a phone |
| ENC-01, ENC-02 | Replacing the encryption key with `auth reencrypt`, and running it without the key that is needed |

## How the sizes were found

A script opened 113 pages of the console, the account pages and the sign-in pages at 1857 × 1070, 1440 × 900 and 390 × 844,
and wrote down the size of every text, control and icon, what is cut, and whether the tabs fit.

| | Before | Now |
|---|---|---|
| Sizes of the text in tabs | 13, 14.3 and 14.9 px | 14.9 px |
| Sizes of page titles in the console | 17, 19, 21, 22 and 25.5 px | 21 px |
| Texts that are cut on a desktop | 19 | 9, all of them longer than the space there is |
| Smallest text | 10 px | 12.5 px |

## What it found

| Ticket | Severity | What went wrong, and how to see it | Fix | Proof |
|---|---|---|---|---|
| UIX-391 | Low | Open a user, then the list of applications: the tabs have another size; "Maintainerd Auth Ide…" is cut beside an empty column | One size; names take the room there is | SIZ-01 to SIZ-06 |
| AUN-040 | Medium | Switch "New Device Notification" on and sign in from another browser: no email comes | The account holder gets an email | NDV-01 to NDV-04 |
| PLT-074 | Medium | Change the encryption key and take the old one away: authenticator apps stop working | `auth reencrypt` | ENC-01, ENC-02 |
| HYG-008 | Medium | Reset a password as the API file says: "New password is required" | The API file has the fields that the server reads | `TestOpenAPIRequestsMatchTheCode` |

Found in the tests themselves: the webhook receiver and the CI issuer were not running at first, so WHK-03 to WHK-05, WID-02
and WID-03 failed. They were started, and the scenarios from there on ran again.

## The upgrade

A copy of the database that the test of v0.2.2 left behind was started with v0.2.3 and then with v0.2.2 again (UPG-01 to
UPG-03). There is no migration in this release.

## Run it again

[tools/](tools/) has the scripts that are new or changed; the others are the ones of
[v0.2.2](../2026-12-29-v0.2.2/tools).
