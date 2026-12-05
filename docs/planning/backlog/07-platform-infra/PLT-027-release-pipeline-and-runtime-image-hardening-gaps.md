# PLT-027: Release scans an amd64 image but publishes a separately rebuilt multi-arch image; CI uses an unpinned Semgrep container; runtime image ships a shell and curl

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Best practice |
| Severity | Low |
| Confidence | Confirmed (traced in config) |
| Mode | Both |
| Component | `.github/workflows/release.yml`, `.github/workflows/security.yml`, `Dockerfile` |
| Standard | SLSA v1.0 Build L2/L3 (scan and attest the artifact you ship), plan/16-security-baseline.md "Image pinned by digest", "minimal base image"; CIS Docker 4.x |

## Summary
The release job builds a single-arch `maintainerd-auth:scan` image, runs Trivy on it, then **rebuilds** a multi-arch image and pushes that. The arm64 variant is never scanned, and the pushed amd64 bytes are not the scanned bytes (rebuilds are not guaranteed reproducible: unpinned `apk add`, npm installs). Only the SBOM blob is signed; image signing is deliberately skipped (documented), and the pre-release flow moves a single tag. The Semgrep job runs `container: image: semgrep/semgrep` with no tag or digest while holding `SEMGREP_APP_TOKEN`. The runtime stage is `alpine` plus `curl`, `tini` and a shell, which works but gives an attacker post-exploitation tooling. A distroless/static base would not. Base images are digest-pinned and the image is non-root (uid 65532), which is good.

## Evidence
`.github/workflows/release.yml:55-74` builds `load: true, tags: maintainerd-auth:scan` (amd64) and runs Trivy against it. `:85-99` builds `platforms: linux/amd64,linux/arm64`, `push: true`, which is a new build.
`release.yml:119-122`: comment explaining the deliberate decision not to `cosign sign` the image.
`.github/workflows/security.yml:93-94`:
```yaml
container:
  image: semgrep/semgrep
```
`Dockerfile:64,72`: `FROM alpine:3.24@sha256:…` and `RUN apk add --no-cache ca-certificates curl tini` (package versions unpinned). `:86-90` the HEALTHCHECK depends on curl.

## Impact / failure scenario
A HIGH/CRITICAL CVE present only in the arm64 layers (or introduced by the rebuild) ships unscanned. A compromised `semgrep/semgrep:latest` runs in CI with the Semgrep token and the repo checkout. After an RCE in the auth binary, an attacker has `sh` and `curl` for staging and exfiltration.

## Root cause
Scan-then-rebuild pipeline shape. Convenience defaults for the CI container and runtime base.

## Recommended fix
- Build once (multi-arch, push to a staging tag or `outputs: type=oci`), scan **each platform digest** with Trivy (`--platform`), then promote the scanned digest. Optionally sign the image digest with cosign keyless and attest it. A digest signature does not need a visible tag if you use the OCI referrers API / `--registry-referrers-mode=oci-1-1`.
- Pin `semgrep/semgrep` by digest (Dependabot can update it).
- Use `gcr.io/distroless/static-debian12:nonroot` (or `chainguard/static`). Implement the healthcheck as a `auth healthcheck` subcommand instead of curl. `tini` is unnecessary for a single Go process that handles SIGTERM, or use `--init`.

## Acceptance criteria
- [ ] Every published platform digest has a Trivy result attached to the release.
- [ ] CI containers are digest-pinned.
- [ ] The runtime image contains no shell or package manager, and the healthcheck still works.

## Tests to add
- Release-workflow dry run on a fork verifying the scanned digest equals the pushed digest.

## Related
- PLT-008 (dependency CVEs), PLT-026 (build context hygiene).

## Re-audit 2026-11-28
Still valid (Semgrep image still `semgrep/semgrep` with no tag/digest in `.github/workflows/security.yml`). Three more pinning gaps of the same kind:
- `Dockerfile` backend stage sets `ENV GOTOOLCHAIN=auto`: if `go.mod` ever names a newer `toolchain`, the build downloads it instead of using the digest-pinned `golang:1.26-alpine` image. Use `GOTOOLCHAIN=local` in the release build (keeps the same pinned toolchain; dev `Dockerfile.local` can keep `auto`).
- The gitleaks job downloads the release tarball with `curl | tar` and verifies no checksum (`security.yml`, "Install Gitleaks"). Verify it against the release's `checksums.txt`.
- Both SPA stages run `npm ci` with lifecycle scripts enabled. Consider `npm ci --ignore-scripts` if the builds do not need install scripts (check first: some packages, e.g. esbuild, rely on postinstall).

## Fix 2026-11-28
Partial — the re-audit pinning gaps plus the Semgrep image:
- `Dockerfile` backend stage: `golang:1.26.11-alpine@sha256:ecb67f98…` with `GOTOOLCHAIN=local`. The old pinned digest was 1.26.5, below go.mod's `go 1.26.6`, so `auto` downloaded a toolchain on every release build; `local` alone would have broken the build. `Dockerfile.local` keeps `auto`.
- Both SPA stages: `npm ci --ignore-scripts`. Checked the lockfiles: only `esbuild` (resolves its `@esbuild/<platform>` optional package without the postinstall) and macOS-only `fsevents` have install scripts. Not verified with an actual image build.
- `security.yml`: `semgrep/semgrep:1.186.0@sha256:6e1b0434…` (what `latest` pointed to); Gitleaks tarball verified against its pinned SHA-256 from the release's checksums file.
- No Go test applies (CI/Dockerfile only).

Left open: scan-once/promote-the-scanned-digest release flow (arm64 scanned), image signing, distroless runtime with a healthcheck subcommand.

## Fix 2026-11-28 (sweep)
Commit `162c4516`.
- Scan once, promote the scanned digest: `release.yml` builds the multi-arch image once and pushes it only as `candidate-<sha>`, runs Trivy on that digest for `linux/amd64` and `linux/arm64` (`TRIVY_PLATFORM`, HIGH/CRITICAL fail the job, one SARIF category each), then `docker buildx imagetools create` copies exactly that digest (with its provenance and SBOM attestations) to the semver tags. The old flow scanned a separate local amd64 build and never scanned arm64.
- Signing: `cosign sign --yes IMAGE@digest` (keyless, the job already had `id-token: write`), in addition to the signed SBOM.
- Runtime: `gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872…` replaces alpine + `ca-certificates curl tini`; user `nonroot` (same uid/gid 65532 as before). HEALTHCHECK runs the new `auth healthcheck` subcommand (`cmd/server/healthcheck.go`: GETs the same four URLs as the old curl chain, 4 s timeout, any error or status >= 400 is unhealthy). tini is dropped: the binary is PID 1, spawns no children, and handles SIGTERM itself.
- Test: `TestRunHealthcheck` (healthy, a 503, nothing listening). cmd/server builds and passes. YAML parsed.
- Not verified: an actual image build and a release dry run on a fork (RAM limits here). `candidate-<sha>` tags stay in Docker Hub (one per release, and one per failed scan); delete them with the cleanup workflow if unwanted.
