# ECO-024: Go SDK `sdk.New` defaults to plaintext gRPC and attaches bearer credentials through an interceptor that bypasses gRPC's transport-security guard and silently drops minting errors

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | maintainerd-sdk `sdk.go`, `credentials.go` |
| Standard | RFC 6750 §5.3 (bearer tokens MUST be protected with TLS); gRPC `PerRPCCredentials.RequireTransportSecurity` |

## Summary
`sdk.New` always installs `insecure.NewCredentials()` as the transport and attaches the caller's token via a unary interceptor. gRPC's built-in protection (a `PerRPCCredentials` whose `RequireTransportSecurity()` returns true is refused on an insecure channel) is therefore skipped. Unless the integrator overrides the transport through `DialOptions`, service tokens that can read secrets are sent in clear text. The interceptor also discards any credential error (`err == nil && tok != ""`). A failed `client_credentials`/`private_key_jwt` mint (for example ECO-004) degrades silently to an **anonymous** call, so the operator sees `Unauthenticated` from the server instead of the real cause.

## Evidence
`maintainerd-sdk/sdk.go:62-66`:
```go
base := []grpc.DialOption{
    grpc.WithTransportCredentials(insecure.NewCredentials()),
    grpc.WithChainUnaryInterceptor(unaryCredsInterceptor(cfg.Credentials)),
}
base = append(base, cfg.DialOptions...)
```
`maintainerd-sdk/credentials.go:33-41`:
```go
func unaryCredsInterceptor(creds Credentials) grpc.UnaryClientInterceptor {
    return func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
        if creds != nil {
            if tok, err := creds.Token(ctx); err == nil && tok != "" {
                ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+tok)
            }
        }
        return invoker(ctx, method, req, reply, cc, opts...)
```
Core's own control client does this correctly. `maintainerd/internal/authctrl/client.go:72-78,146-159` uses `grpc.WithPerRPCCredentials` with `RequireTransportSecurity()` tied to TLS, and returns minting errors.

## Impact / failure scenario
An external service built from the README (`sdk.New(ctx, sdk.Config{SecretAddr: "secret:9092", Credentials: sdk.PrivateKeyJWT(...)})`) sends its bearer token, whose permissions include `secret:GetSecret`, in clear text over the network. A credential misconfiguration produces opaque `Unauthenticated` errors instead of "token endpoint rejected: …".

## Root cause
A development-first default ("the defaults are insecure for local/dev", per the `sdk.go:42-43` comment) in a library meant for production consumers.

## Recommended fix
- Require an explicit transport choice: `Config.TLS *tls.Config` (default system roots), with `Insecure: true` allowed only when set explicitly.
- Replace the interceptor with a `credentials.PerRPCCredentials` implementation whose `RequireTransportSecurity()` returns true, and propagate `Token()` errors (return `codes.Unauthenticated` with the wrapped cause client-side).

## Acceptance criteria
- [ ] `sdk.New` without TLS config and without `Insecure: true` errors (or defaults to TLS).
- [ ] A failing credential surfaces its error from the RPC call instead of sending an anonymous request.

## Tests to add
- Unit test: a credential returning an error makes the RPC fail with that error, and no anonymous request is sent.
- Unit test: a bearer on an insecure channel is refused unless explicitly allowed.

## Related
ECO-004, ECO-010.

## Fix 2026-12-02
- `sdk.go`: the transport is TLS (`Config.TLS`, nil = system roots) unless `Config.Insecure: true` is set explicitly. `DialOptions` are still appended last.
- `credentials.go`: the interceptor is replaced by a `credentials.PerRPCCredentials` whose `RequireTransportSecurity()` is true unless `Insecure` is set, so gRPC refuses a bearer on a plaintext channel. A `Token()` error fails the RPC with that error (`sdk: credentials: …`); no anonymous request is sent.
- Preserved: `Credentials`, `StaticToken`, `Anonymous` and the token sources are unchanged. No in-workspace consumer calls `sdk.New`.
- Tests: `TestCredentialErrorFailsTheCall`, `TestNewRefusesPlaintextBearerUnlessInsecure` (new `sdk_test.go`). They do not compile against the old code (no `perRPCCredentials`, no `Insecure`); the old interceptor sent the call anonymously on a mint error.
