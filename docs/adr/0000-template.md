# ADR-NNNN: <decision in a few words>

- Status: proposed | accepted | superseded by ADR-NNNN
- Date: YYYY-MM-DD
- Tickets: <ticket ids, if any>

## Context

What forces the decision: the problem, the constraints, and the options that
were on the table. State facts, not history of the code.

## Decision

The rule the code follows, in one or two paragraphs. Name the code that
implements it (`internal/<package>/<file>.go`).

## Consequences

What becomes easier, what becomes harder, and what a contributor must not
undo without writing a new ADR.

---

When to write one: a choice between real alternatives that a later reader
could reasonably "fix" back the other way. Code comments state the current
rule and why in at most about eight lines and link the ADR
(`// See docs/adr/NNNN-<title>.md.`). Incident narratives go in the commit
message or the ticket, not in the source.
