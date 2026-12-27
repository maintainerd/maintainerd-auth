# PLT-068: A redirecting webhook receiver loses the event, and the delivery looks fine

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | internal/webhook |

## What happened
A receiver that answers with 301, 302 or 303 (a moved page, a missing slash, a sign-in wall) was followed. Following turns the POST into a GET **without the event**, still carrying the signature headers. The page behind the redirect answers 200, so the delivery was marked **Success** while the event was lost.

## Fix
- `SafeDeliveryClient` never follows a redirect; a 3xx answer is a failure, is retried, and the list says "Redirects are not followed: use the final address".
- A webhook address can no longer hold a username and password: they would be stored and shown in clear.

This is what Stripe, GitHub and Svix do: a redirect is not a delivery.

## Proof
`TestAttemptOnce_RedirectIsAFailure`, `TestSafeDeliveryClient_Redirects`; by hand with a real HTTPS receiver that answers 302.
