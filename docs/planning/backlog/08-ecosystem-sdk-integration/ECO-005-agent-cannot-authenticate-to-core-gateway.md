# ECO-005: Outside development, maintainerd-agent can never obtain a token that core's AgentGateway accepts

| Field | Value |
|---|---|
| Status | ⬜ Todo — core and agent halves deferred until core is built (ADR-0006); the SDK side is ready |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (traced in code; every link verified. Runtime check: run agent+core with `APP_ENV=production` and `AGENT_CLIENT_*` set, and expect `Unauthenticated`/`PermissionDenied` on `Register`) |
| Mode | Ecosystem |
| Component | maintainerd-agent `cmd/agentd/bootstrap.go`; maintainerd-sdk `tokensource.go`; maintainerd `internal/grpcserver/interceptor.go`, `internal/steward/builtin.go`, `cmd/server/bootstrap.go` |
| Standard | RFC 9068 §4 (aud), RFC 7523 |

## Summary
In production the agent must present an auth-minted bearer token on every AgentGateway call. Core verifies it against `AUTH_AUDIENCE` (core's API identifier) and requires the permission `core:agent:gateway`. Three independent defects mean no configuration can satisfy this:
1. The SDK `PrivateKeyJWT` credential the agent prefers omits `client_id`, so auth refuses the mint (ECO-004).
2. Neither of the agent's credentials (`PrivateKeyJWT` or `ClientCredentials`) requests an audience, so auth stamps `aud = <agent client_id>`, which core's verifier rejects.
3. Nothing in the steward catalog or setup grants `core:agent:gateway` to the agent's client, so even a correctly-audienced token would get `PermissionDenied`.
Development mode hides all three because the guards open.

## Evidence
`maintainerd-agent/cmd/agentd/bootstrap.go:280-292`. No `Audience` is set on either credential:
```go
return sdk.PrivateKeyJWT(sdk.PrivateKeyJWTConfig{
    TokenEndpoint: config.AuthTokenURL, ClientID: config.AgentClientID, PrivateKeyPEM: pem,
})
...
return sdk.ClientCredentials(sdk.ClientCredentialsConfig{
    TokenEndpoint: config.AuthTokenURL, ClientID: config.AgentClientID, ClientSecret: config.AgentClientSecret,
})
```
`maintainerd-agent/cmd/agentd/bootstrap.go:125-134`. Outside dev, missing creds is fatal, so this path is mandatory.

`maintainerd-auth/internal/oauth/service_token.go:594-615`. Without `audience`/`resource`, `aud = *client.Identifier` (`:603`).

`maintainerd/cmd/server/bootstrap.go:284,342-360`: `sdkauth.NewVerifier(ctx, config.AuthJWKSURL, config.AuthIssuer, config.AuthAudience)` is shared by the gRPC guard (`resolveGRPCGuard`).

`maintainerd/internal/grpcserver/interceptor.go:38,50,106`:
```go
const gatewayPermission = "core:agent:gateway"
corev1.AgentGatewayService_Register_FullMethodName: gatewayPermission,
if required != "" && !claims.hasPermission(required) { return nil, status.Errorf(codes.PermissionDenied, ...
```
`maintainerd/internal/steward/builtin.go:44-47,134`. The agent client's grants are runtime/secret actions only:
```go
agentActions := []string{ "runtime:Run", "runtime:Stop", "runtime:Restart", "runtime:ReadLogs", "runtime:Exec", "runtime:ReadStats", "secret:GetSecret" }
client("agent", agentAud, agentActions),
```
`grep core:agent:gateway` across `maintainerd/internal` finds only its declaration (`internal/platform/authz/authz.go:208`), its registration list (`authz.go:244`), and the interceptor. No grant to any agent principal exists.

## Impact / failure scenario
A production (non-`development`) install cannot run any workload. The agent either fails to mint (private key) or is rejected on `Register`/`PullWork` (secret), so core's control loop never turns. The README demo flow "Core → Agent → Docker" only works because the dev stack runs `APP_ENV=development`.

## Root cause
The agent↔core contract (audience + permission) is defined in core, while the agent's identity is provisioned by the steward catalog and minted by the SDK. Nothing ties the three together, and there is no non-dev end-to-end test.

## Recommended fix
- Fix ECO-004 (send `client_id`).
- Add `AGENT_CORE_AUDIENCE` (default `CORE_API_AUDIENCE`) to the agent and pass it as `Audience` on both credentials.
- In setup/steward: link the agent's client to core's API (`client_apis`) and grant it `core:agent:gateway` (`client_permissions` or a role), in both the setup-window and post-setup appliers (see ECO-006).
- Add a production-mode compose profile (no `APP_ENV=development`) to CI that runs Register → PullWork → ReportStatus.

## Acceptance criteria
- [ ] With `APP_ENV=production`, the agent registers, heartbeats, and pulls work from core using auth-minted tokens.
- [ ] Core logs show the agent principal authorized by `core:agent:gateway`.

## Tests to add
- Agent unit test: built credentials carry `Audience` = core audience.
- Steward catalog test: the agent client is linked to core's API and holds `core:agent:gateway`.
- An e2e non-dev smoke test of the control loop.

## Related
ECO-004, ECO-006, ECO-027. Areas 05 (IAM grants) and 07 (infra/CI).

## Fix 2026-12-03
No change needed in the SDK: `PrivateKeyJWTConfig` / `ClientCredentialsConfig` already send `client_id` and take `Audience`.

**Owner actions** (not done: core holds uncommitted work, and the agent is outside this pass):
1. maintainerd-agent `cmd/agentd/bootstrap.go:280-292`: add `Audience: config.AgentCoreAudience` to both `sdk.PrivateKeyJWTConfig` and `sdk.ClientCredentialsConfig`. Add `AgentCoreAudience` to the agent config, read from `AGENT_CORE_AUDIENCE` and defaulting to `CORE_API_AUDIENCE`. It must equal core's `AUTH_AUDIENCE`.
2. Core `internal/steward/catalog.go` `ServiceClientSpec`: add the field ``APIGrants map[string][]string `json:"apiGrants,omitempty" yaml:"apiGrants,omitempty"` `` (API identifier → permission names). In `builtin.go`, give the agent client `APIGrants: {coreAud: {"core:agent:gateway"}}`. `coreAud` needs `case "core": return c.CoreAudience` in `setup.Config.AudienceFor` (`internal/setup/config.go:164`).
3. Core `internal/authctrl/applier.go` `EnsureServiceClient`, on both the create and the already-exists paths: for each grant, find the API by identifier, then call `AddClientAPIs{TenantId, ClientId, ApiIds:[apiID], ActorUserId}` and `AddClientAPIPermissions{TenantId, ClientId, ApiId, PermissionIds, ActorUserId}`. Both RPCs are already in core's vendored `client.proto:33,36`. Apply the same in the setup-window applier.
4. Test: `TestBuiltinCatalog` asserts that the agent client grants `core:agent:gateway` on `CoreAudience`. An applier fake records the two RPCs. Then run agent and core with `APP_ENV=production` and expect `Register` to succeed.

## Update 2026-12-06 (ADR-0006)
- **Deferred**: every open item is in maintainerd (core) and maintainerd-agent, which are not built yet. They are kept here as the specification.
- **Contract:** [`docs/integration/core.md`](../../../integration/core.md) §3 (bootstrap step 4 registers core's own API with `core:agent:gateway`) and §5 (provision a service client: `CreateClient`, `AddClientAPIs`, `AddClientAPIPermissions`). The agent requests `audience=<core API identifier>` with `sdk.PrivateKeyJWT`.
- No auth-side gap remains for this ticket.
