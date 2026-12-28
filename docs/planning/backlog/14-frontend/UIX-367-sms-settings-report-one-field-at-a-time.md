# UIX-367: SMS settings report one missing field at a time and keep the old account

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | `web/console/src/pages/messaging/sms/SMSConfigPage.tsx` |

## Summary
With an empty Twilio form only the auth token was reported; the account and the number came one save later. The message spoke of "the previous provider's secret" also when the previous one was the log writer, which has none. After switching provider the account of the old one stayed in the field, so AWS SNS, which may do without keys, was given a Twilio account and asked for its secret. Nothing said that a daily limit of 0 means no limit.

## Fix
All missing fields at once, in the order of the form. The account is cleared when the provider changes and comes back with the saved one. The description explains 0; the largest limit is 1,000,000.

## Proof
Web tests; 24 attempts by hand (`tools/scripts/sms1.mjs`).
