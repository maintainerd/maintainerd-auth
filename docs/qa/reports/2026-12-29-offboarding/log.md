# Somebody leaves the company: hands-on test, 2026-12-29

What happens to a person's sign-ins when an administrator closes the account. Tested because it is the first thing that somebody who runs an identity provider asks. It found [OAU-052](../../../planning/backlog/02-oauth-oidc-flows/OAU-052-tokens-of-a-closed-account-are-still-vouched-for.md).

- **How:** a real browser (Chromium) for the people: the administrator in the console, the colleagues on the sign-in, consent, device and approval pages. What an app's server does (redeem, renew, exchange, introspect) is sent as plain requests. The pictures of each step were looked at; they stay in the test workspace, to keep the repository small.
- **On what:** the server with both web apps, on an empty database, behind its TLS edge: one company, an app (Pinelog) and a backend, five people. Once on `main` a1b90db9 and once with the fix, on the evening of 2026-12-29.
- **"9 tokens":** three sign-ins (browser, device code, approval by email), and for each the token itself, the one the backend got by passing it on, and the one it got to act on the person's behalf.
- **Result:** 7 of 15 passed before the fix, 15 of 15 with it. No page error and no 5xx from a page in either run.

| # | Scenario | Expected | Before the fix | With the fix |
|---|---|---|---|---|
| OFF-01 | **A colleague uses the app in every way**<br>Maya signs in to Pinelog in the browser, connects a device with a code, and approves a sign-in from an email; the backend passes her tokens on and acts for her; ask introspection about every token | All tokens are valid | ✅ | ✅ All 9 tokens valid |
| OFF-02 | **Suspend her in the console**<br>Users, Maya, Suspend User, confirm | The dialog says what happens; the user is shown as suspended | ✅ | ✅ Dialog: "They will be immediately logged out and cannot sign in."; then "User status updated to Suspended" |
| OFF-03 | **Her tokens stop at once**<br>Ask introspection about every token she had, however she got it | All refused, also those of the device, the email approval and the backend | ❌ 6 of 9 tokens still valid: all of the device and of the email approval | ✅ All 9 tokens refused |
| OFF-04 | **Nothing can be renewed or traded**<br>Use every refresh token; exchange every access token, for itself and on her behalf | Every request answers invalid_grant | ❌ All 9 tokens could be exchanged for new ones | ✅ Every renewal and exchange answers invalid_grant |
| OFF-05 | **Sign-ins that were under way**<br>A device and an email request that she approved before the suspension ask for their token now | Both refused | ✅ | ✅ invalid_grant for both |
| OFF-06 | **The app is told**<br>The app has a back-channel logout address | It gets a logout message | ✅ | ✅ The app got a logout message that names the person |
| OFF-07 | **Her open browser**<br>Reload the account page that is still open, then sign in again | Signed out; the new sign-in is refused with the reason | ✅ | ✅ Account is not active |
| OFF-08 | **The backend's own token still works**<br>Ask introspection about the token the backend got for itself | Valid: no person is behind it | ✅ | ✅ Valid, also after an exchange |
| OFF-09 | **She comes back**<br>Activate her in the console; she signs in again | The new sign-in works; the refresh tokens and the browser token of before stay closed | ✅ | ✅ Signed in; everything from before stays closed |
| OFF-10 | **Deactivate instead of suspend**<br>The same with Omar and Deactivate User | As for the suspension: tokens refused, nothing renewed, the app is told | ❌ 6 of 9 tokens still valid | ✅ All 9 tokens refused. Every renewal and exchange answers invalid_grant. The app got a logout message that names the person |
| OFF-11 | **Delete the account**<br>The same with Lena and Delete User | Tokens refused, nothing renewed or traded | ❌ 6 of 9 tokens still valid, all 9 exchanged for new ones | ✅ All 9 tokens refused. Every renewal and exchange answers invalid_grant |
| OFF-12 | **The app is told about a deleted account**<br>As before; the app has a back-channel logout address | It gets a logout message | ❌ No message | ✅ The app got a logout message that names the person |
| OFF-13 | **A sign-in code of a deleted account**<br>The app redeems a code that it got just before the deletion | Refused with invalid_grant, not a server error | ❌ 500 `server_error` | ✅ 400 invalid_grant |
| OFF-14 | **Somebody who signed up by himself**<br>Ivan opens the app, chooses Sign up, creates his account and works as Maya did; then suspend him | All tokens valid while he works, also those the backend uses on his behalf; all refused afterwards | ❌ The token the backend uses on his behalf was refused while he worked; 6 of 9 tokens valid after the suspension | ✅ While he works: All 9 tokens valid. After: All 9 tokens refused |
| OFF-15 | **Signing out closes the tokens of that sign-in**<br>Nina, who stays, signs out in her browser; the backend tries to trade the token of that sign-in | Token refused and not traded; the device that she connected goes on working | ❌ Exchanged for a new token after the sign-out | ✅ Browser token refused and not traded; the device still works |

## Not a bug, but good to know

- An API that only checks the signature of a token cannot see that an account is closed. It accepts the token until it expires, 15 minutes by default. Introspection sees it at once ([integration guide](../../../integration.md#6-introspection-and-revocation)).
- Suspending needs an administrator with a fresh second factor. A machine's token is refused on the management API (403), so another system cannot close accounts by itself. There is no SCIM.
- When a suspended person is activated again, everything from before the suspension stays closed, except a device's access token that has not expired yet: it works again until it does. Its refresh token does not.

## Run it again

`tools/up.sh` starts a build on an empty database and `node tools/off.mjs` runs the scenarios; both have the paths of the test workspace. The automatic versions are `tests/e2e/offboarding_test.go` and `web/e2e/tests/console/users/offboarding.spec.ts`.
