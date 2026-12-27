# PLT-067: A second tenant cannot be opened in the quickstart

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Usability |
| Severity | Medium |
| Confidence | Confirmed (hands-on test behind the quickstart's nginx, 2026-12-28) |
| Mode | Both |
| Component | `examples/quickstart` |

## Summary
The console creates further tenants and links to their own addresses, `<tenant>.console.…` and `<tenant>.identity.…`. The quickstart's nginx answered only for the first tenant's, and nothing said that a hosts line is needed.

## Acceptance criteria
- [x] nginx and the generated certificate cover the addresses of further tenants.
- [x] The quickstart guide says which hosts line to add.

An existing quickstart keeps its certificate: delete `certs/` and run `setup.sh` again, or accept the browser's warning.
