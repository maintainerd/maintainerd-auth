# PLT-061: The image does not read the `.env` mounted at `/.env`, so the quickstart does not start

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug · Regression |
| Severity | High (blocked v0.2.0) |
| Confidence | Confirmed on the demo server |
| Mode | Standalone |
| Component | `Dockerfile` |

## Summary
The server reads `.env` from its working directory. The quickstart and the demo mount it at `/.env`, which worked while the image started in `/`. The distroless `nonroot` base (PLT-027) starts in `/home/nonroot`, so the server found no file and stopped: `required environment variable "APP_PUBLIC_HOSTNAME" is not set`.

No test ran the image as users do. The load and ZAP stacks pass the settings as environment variables, and the quickstart had only been tried with the binary, outside Docker.

## Acceptance criteria
- [x] The image reads a `.env` mounted at `/.env`.
- [x] CI starts the unmodified quickstart with the image it built, and asks for the discovery document, the setup page and the setup status through nginx.

## Fix 2026-12-26
- `WORKDIR /` in the runtime stage. The process still runs as uid 65532 and cannot write there.
