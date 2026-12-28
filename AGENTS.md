# Working in this repo (for AI agents and humans)

This file is the standing brief for any agent working on the Axiovex
Opportunity Scanner. Read it before changing anything.

## What this is

An MCP server and CLI that scan SAM.gov contract opportunities against a
configurable filter profile, with a seen ledger so each notice is reported
once (and once more when it changes). Procurement notices only: never add
grants or financial-assistance searching, bid scoring, or any action inside
SAM.gov. The scanner reads public notices and reports them.

## Specification flow (spec-kit + AEE)

- The specification of record lives in `specs/001-opportunity-scanner/`:
  `spec.md` (behavior and contracts), `plan.md` (design), `claims.md` (AEE
  claims, each with a falsifier and test cases), `tasks.md` (work record).
- Behavior changes start in the spec: amend `spec.md`, add or amend the
  claim and its falsifier in `claims.md`, record the work in `tasks.md`,
  then change code. A change with no claim and no test is not done.
- Amendments are dated and appended to the spec, never silently rewritten
  history. The original text stands; the amendment records what changed and
  why.

## Test scoping

- Tests run scoped to the change: the touched module's tests plus its
  direct dependents. For most changes here that is the project suite
  (`python3 -m unittest discover -s tests`), which is small and fully
  mocked (no network, no API key).
- The full suite runs in full only for a major release, or when explicitly
  asked. Record the command, the count, and the result in `tasks.md` for
  every run you rely on.
- A claim is only as good as its test. When a claim's falsifier cannot be
  exercised by a test, say so in `claims.md` instead of implying coverage.

## Changelog discipline

- Every user-facing change gets an entry in `CHANGELOG.md` under
  `## [Unreleased]`, in Keep a Changelog categories (Added, Changed,
  Deprecated, Removed, Fixed, Security), in the same commit as the change.
- At release, the Unreleased entries move under the new version heading
  with the release date, and a fresh empty Unreleased section opens.

## Semantic versioning

- Versions follow semver: MAJOR for breaking tool or profile-schema
  changes, MINOR for backward-compatible features, PATCH for fixes.
- The version lives in `pyproject.toml` and `src/samgov_scanner/__init__.py`
  (`__version__`); the two must agree. Releases are tagged `vX.Y.Z` and the
  GitHub release notes come from the CHANGELOG entry for that version.

## Credentials: the hard rule

- The SAM.gov API key never appears in code, documentation, logs,
  command-line arguments, test fixtures, or the seen ledger. No exceptions,
  no placeholders that look like real keys.
- The key reaches a request only inside `src/samgov_scanner/transport.py`:
  through the connector credential exchange when it is available, otherwise
  from the `SAM_GOV_API_KEY` environment variable. No other module reads
  that variable or builds an `api_key` parameter. The test suite scans the
  source to enforce this; keep it green.
- Test fixtures use obviously fake values or the sentinel surrogate URL,
  never a real key, and never a value shaped like one.

## Rate discipline

- SAM.gov keys for accounts with an entity role allow 1,000 requests per
  day. A scan makes one wide pull per NAICS code in the profile
  (`limit=1000`) plus pagination. Never add per-notice fan-out to a scan,
  and never retry an HTTP 429 inside a call: the next run is the retry.

## Layout

- `src/samgov_scanner/`: `client.py` (API requests and normalization),
  `transport.py` (network and credential, the only such module),
  `filters.py` (filter profiles), `ledger.py` (seen ledger), `scan.py`
  (shared scan path and digest), `server.py` (MCP tools), `errors.py`.
- `bin/scan.py`: the CLI. It calls the same `run_scan` the MCP `scan_new`
  tool calls; do not fork the logic.
- `examples/`: example filter profiles. `skills/`: the agent skill file
  for using this server. `tests/`: the unit suite.
