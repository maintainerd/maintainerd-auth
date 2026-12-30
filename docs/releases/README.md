# Releases

Every release says what is in it, how it was tested and what the security scanners found. The documents are part of the
source code of that release, so they show what was true on the day it came out.

| Release | What changed | How it was tested | Security |
|---|---|---|---|
| **v0.2.4** | [Notes](v0.2.4.md) | [Test report](v0.2.4/test-report.md) | [Security report](v0.2.4/security-report.md) |
| v0.2.3 | [Notes](v0.2.3.md) | [Test report](v0.2.3/test-report.md) | [Security report](v0.2.3/security-report.md) |
| v0.2.2 | [Notes](v0.2.2.md) | [Test report](v0.2.2/test-report.md) | [Security report](v0.2.2/security-report.md) |
| v0.2.1 | [Notes](v0.2.1.md) | [Test report](v0.2.1/test-report.md) | [Security report](v0.2.1/security-report.md) |
| v0.2.0 | [Notes](v0.2.0.md) | Before this standard | Before this standard |

All scenarios tested by hand, under the release in which each passed for the first time: [Test cases](../qa/test-cases.md).

## What every release must have

| Document | What it says |
|---|---|
| `docs/releases/vX.Y.Z.md` | The notes shown on the GitHub release: what to do before the upgrade, what changed, known limits. It links to everything below |
| `docs/releases/vX.Y.Z/test-report.md` | Every scenario with its steps, what was expected, what was seen and the status, plus the automatic tests |
| `docs/releases/vX.Y.Z/security-report.md` | What GitHub's scanners and the others reported, and what happened with each: fixed, or why it is not a problem |
| `CHANGELOG.md` | A section for the version, with the ticket of every change |
| `SECURITY.md` | Links to the reports of the latest release |
| `docs/qa/test-cases.md` | The list of all scenarios. It only grows, and every scenario on it has a result in the new test report |

The release job runs `node scripts/release/docs.mjs --check vX.Y.Z` first. It stops, before anything is built or
published, when a document or a link is missing, when a scenario has no result or failed, or when a placeholder is left.

## Rules

- **Say it as it is.** A scenario that was not tested is listed as "Not tested", with the reason. A scanner finding that
  stays open is listed with the reason.
- **Test the build that is released.** After the last fix, the scenarios run again from an empty database.
- **Every bug adds a scenario**, so that the next release is tested for it too.
- **No secrets** and no data of real people in the evidence.

## Writing the documents

1. Run the scenarios. The run writes one line of JSON for each: `id`, `area`, `title`, `steps`, `expected`, `status`
   (`pass`, `fail` or `not tested`) and `actual`. The scripts of the last run are in the
   [hands-on test](../qa/reports/2026-12-29-v0.2.2/tools), and those that v0.2.3 added are [beside them](../qa/reports/2026-12-30-v0.2.3/tools).
2. `node scripts/release/docs.mjs --import results.jsonl vX.Y.Z` adds the results. A scenario that passes for the first
   time gets this release.
3. Fill in `intro`, `facts` and `automatic` in `docs/releases/vX.Y.Z/results.json`, and write the notes and the security
   report.
4. `node scripts/release/docs.mjs` writes the test report and the list of scenarios.
5. Continue with the [release checklist](../operations/release-preflight.md).
