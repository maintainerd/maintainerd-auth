# ADR-0005: Narrow ports, a small shared kernel, transactions in the context

- Status: accepted
- Date: 2026-12-06
- Tickets: ARC-002, ARC-004, ARC-010, ARC-012, DAT-019

## Context

Domain packages under `internal/` do not import each other. A consumer
declares a port in its own `deps.go`, and `internal/app` implements it with an
adapter over the owning domain.

That rule prevents import cycles and lets each domain test against fakes. Its
current form, though, is the heaviest version of the pattern:

- **Ports mirror whole repositories.** For example, `authn.UserRepository`
  has Create, Find*, Update* and `WithTx`, instead of only the calls `authn`
  makes.
- **Consumers copy whole models.** For example, `authn.User` copies
  `user.User`, so every adapter maps in both directions (`*_models.go`).
- **The ORM leaks through the ports.** `WithTx(tx *gorm.DB)` appears in
  222 methods.
- **Domains call each other's repositories** rather than the owning service.

As a result, `internal/app` holds 36 adapter files, about 4,565 lines, and
most of that is mechanical forwarding and mapping.

Comparable Go servers keep the isolation with far less glue:

- Ory Kratos and Hydra use one registry that satisfies small per-domain
  provider interfaces.
- Dex and Mattermost share one types package.

## Decision

1. **A port lists only what its consumer calls.** Most ports are one to five
   methods. Declare a port per use, not per repository.
2. **Cross-domain data travels as small shared read types** in
   `internal/shared`, the shared kernel. Examples are a user summary, a
   tenant reference and a client reference.
   - The owning domain fills these types; consumers never copy a whole model.
   - A type belongs in the kernel only if at least two domains use it.
   - Writes stay with the owning domain.
3. **Transactions live in the context.**
   - `database.RunInTx(ctx, db, fn)` opens a transaction and passes a
     context that carries it.
   - Repositories reach the database through `database.Conn(ctx, db)`, which
     returns that transaction when present.
   - Ports and services take no `*gorm.DB` and have no `WithTx`.
4. **Cross a domain boundary through the owning service's narrow interface,**
   not through its repository.
5. **`internal/app` keeps an adapter only where the shapes really differ.**
   Otherwise it passes the owning service straight to the consumer's port
   (Go interfaces are satisfied implicitly).

## Consequences

- **Less mechanical code.** Most forwarding and mapping code goes away. A new
  column touches the owner and, only if shared, one kernel type.
- **Cycles stay impossible.** `tests/arch` still forbids sibling-domain
  imports. New ratchets count `WithTx(` methods and adapter lines in
  `internal/app`; both may only shrink.
- **Migration is incremental.** Each change moves whole domain pairs. Behaviour
  and the route snapshot do not change.
- **The kernel needs discipline.** Anything added to `internal/shared` needs a
  second consumer. A kernel type that grows into a full model is a regression.
