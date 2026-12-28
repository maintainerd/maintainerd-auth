# AUN-037: Backup codes are hard to read and to type

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Improvement |
| Severity | Low |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | `internal/mfa/service_mfa_backup_code.go` |

## Summary
A backup code was ten characters of mixed case with look-alikes (`0`/`O`, `1`/`l`/`I`), and had to be typed exactly. People copy these from paper, after losing their phone, with few tries before they are locked out.

GitHub (`xxxxx-xxxxx`) and Google (digits in groups, spaces ignored) do it like this.

## Acceptance criteria
- [x] New codes are two groups of five, lower case, without `0`, `1`, `i`, `l` and `o`. About 49 bits.
- [x] Capitals, spaces and dashes do not matter when a code is typed.
- [x] Codes given out before still work, typed as they were.
- [x] Sign-in, recovery and step-up check a code in one place.
