# PLT-065: Text messages can never be sent through Vonage or Amazon SNS

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (form test and code, 2026-12-28; it was listed as a known limit without a ticket) |
| Mode | Both |
| Component | `internal/platform/sms`, `internal/notifier`, SMS settings page |

## Summary
The console offers Twilio, Vonage and Amazon SNS. Only Twilio's fields were passed on: Vonage sent without its key, secret and sender, and SNS used the server's own AWS account and region instead of the keys that were entered. Vonage also answers 200 when it refuses a message, which counted as sent. The form saved a configuration without an account, a number or a secret, which can never send.

"Test mode" promised that real people get no messages. Nothing read it: every message went out, by email and by text.

## Acceptance criteria
- [x] Each provider gets what was saved. SNS has a region field, and works without keys on a server with its own AWS credentials.
- [x] A message that Vonage refuses is reported as not sent.
- [x] The form and the API refuse a configuration that can never send, on the field that is missing.
- [x] The Test mode switch is gone. `test_mode` stays accepted by the API and does nothing.

Checked against a stand-in for each service, because there is no account to test with: a real message through Vonage and SNS is still to be sent by somebody who has one.

References: Amazon SNS `AWS.SNS.SMS.SenderID` (1 to 11 alphanumeric characters, at least one letter, no spaces); Vonage SMS API, `messages[].status`.
