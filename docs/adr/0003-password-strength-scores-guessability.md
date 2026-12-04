# ADR-0003: Password strength scores guessability, not character classes

- Status: accepted
- Date: 2026-12-04
- Tickets: ARC-021

## Context

A tenant policy can require a minimum strength score. A composition counter
(a point per upper/lower/digit/symbol class plus length bands) contradicts the
default policy and scores the wrong thing:

- The shipped default follows NIST SP 800-63B and turns composition rules
  off. A composition-based score re-imposes them the moment a tenant sets
  `MinStrengthScore` above 0.
- `Passw0rd!` hits every class and scores high; `correct horse battery staple`
  hits one and scores low. The first falls in milliseconds, the second does
  not.

## Decision

The score estimates guessability, as NIST 800-63B §5.1.1.2 and OWASP ASVS V2.1
intend. The estimator follows zxcvbn's shape: decompose the password into
recognizable patterns, cost each by the guesses an attacker who knows the
pattern needs, and charge leftover characters at zxcvbn's flat 10 guesses per
character whatever the alphabet. Character classes earn nothing. Scores use
zxcvbn's published log10 bands.

Code: `internal/platform/security/strength.go`
(`EstimatePasswordGuessesLog10`, `PasswordStrengthScore`).

## Consequences

- This is not a full zxcvbn port: there is no frequency-ranked dictionary and
  no exhaustive leet search, so it under-detects dictionary words inside long
  passphrases. It errs toward calling a password weaker than zxcvbn would,
  never stronger.
- A full port can replace `EstimatePasswordGuessesLog10`; keep the score
  thresholds as they are.
- Do not add points for character classes; that brings composition rules back
  through the score.
