# PLT-063: Setup script cannot recover from a taken port

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (CI run 52125225496, 2026-12-27) |
| Mode | Both |
| Component | `examples/quickstart/setup.sh` |

## Summary
With port 80 or 443 in use, setup.sh says so and asks to run it again once the port is free. The second run then started the leftover nginx container, which Docker had left without its network: everything ran and nothing answered. The script now removes that container when the start fails, so the next run makes a new one.

## Acceptance criteria
- [x] Running setup.sh again after the port is free brings the quickstart up.
