# Working in this repo (for AI agents and humans)

This file is the standing brief for any agent working on the
Axiovex Opportunity Scanner suite. Read it before changing
anything.

## What this is

A Go monorepo with three MCP servers and CLIs, one per opportunity
source, sharing internal packages for filter profiles, the seen
ledger, and digest rendering:

- `cmd/samgov-scanner` — SAM.gov contract opportunities
  (procurement only), spec 001.
- `cmd/michigan-scanner` — Michigan state opportunities, spec 002.
  No lawful programmatic public route exists today; the shipped
  source returns `route_unavailable`. Never add scraping,
  authenticated access, or web-UI automation for SIGMA VSS.
- `cmd/grants-intel` — Grants.gov grant opportunities,
  **intelligence only**, spec 003. It never submits, starts, or
  prepares an application, and nothing in it may present Axiovex
  as an applicant (Axiovex's SAM.gov Financial Assistance Response
  is No).

Each server reads public notices and reports them. None of them
scores or ranks bids, and none takes any action in SAM.gov,
SIGMA, or Grants.gov. The SAM.gov server stays procurement-only:
grants visibility lives in `grants-intel` alone, under its
intelligence-only rule.

## Specification flow (spec-kit + AEE)

- The specifications of record live in `specs/`: `001-opportunity-scanner/`
  (SAM.gov), `002-michigan-scanner/`, `003-grants-intelligence/`,
  each with `spec.md` (behavior and contracts), `plan.md` (design),
  `claims.md` (AEE claims, each with a falsifier and test cases),
  and `tasks.md` (work record).
- Behavior changes start in the owning spec: amend `spec.md`, add
  or amend the claim and its falsifier in `claims.md`, record the
  work in `tasks.md`, then change code. A change with no claim and
  no test is not done.
- Amendments are dated and appended to the spec, never silently
  rewritten history. The original text stands; the amendment
  records what changed and why.

## Test scoping

- Tests run scoped to the change: the touched package's tests plus
  its direct dependents. The suite is small and fully mocked (no
  network, no API key): `go test ./...`.
- The full suite runs in full only for a major release, or when
  explicitly asked. Record the command, the count, and the result
  in `tasks.md` for every run you rely on.
- A claim is only as good as its test. When a claim's falsifier
  cannot be exercised by a test, say so in `claims.md` instead of
  implying coverage.

## Build

```bash
go build ./...                                   # everything compiles
go vet ./...                                     # static checks
gofmt -l cmd internal                            # formatting (no output = clean)
go test ./...                                    # the suite
go build -o dist/samgov-scanner ./cmd/samgov-scanner
go build -o dist/michigan-scanner ./cmd/michigan-scanner
go build -o dist/grants-intel ./cmd/grants-intel
```

## Changelog discipline

- Every user-facing change gets an entry in `CHANGELOG.md` under
  `## [Unreleased]`, in Keep a Changelog categories (Added,
  Changed, Deprecated, Removed, Fixed, Security), in the same
  commit as the change.
- At release, the Unreleased entries move under the new version
  heading with the release date, and a fresh empty Unreleased
  section opens.

## Semantic versioning

- Versions follow semver: MAJOR for breaking tool or profile-schema
  changes, MINOR for backward-compatible features, PATCH for fixes.
  The suite versions together: one version for all three servers.
- The version lives in `internal/version` (`Version`) and nowhere
  else; every binary stamps it (`--version`, MCP server info).
  Releases are tagged `vX.Y.Z` and the GitHub release notes come
  from the CHANGELOG entry for that version.

## Credentials: the hard rule

- The SAM.gov API key never appears in code, documentation, logs,
  command-line arguments, test fixtures, error text, or the seen
  ledger. No exceptions, no placeholders that look like real keys.
- The key reaches a request only inside `internal/samgov/transport.go`:
  through the connector credential exchange (authd, over its unix
  socket) when it is available, otherwise from the
  `SAM_GOV_API_KEY` environment variable. No other file reads that
  variable or builds an `api_key` parameter, and transport errors
  are unwrapped so a URL carrying the credential parameter never
  reaches an error message. The test suite scans the source to
  enforce this (TC-3b, TC-3f); keep it green.
- Test fixtures use obviously fake values or the sentinel surrogate
  URL, never a real key, and never a value shaped like one.
- The Michigan and grants servers hold no credentials at all.

## Rate discipline

- SAM.gov keys for accounts with an entity role allow 1,000
  requests per day. A scan makes one wide pull per NAICS code in
  the profile (`limit=1000`) plus pagination. Never add per-notice
  fan-out to a scan, and never retry an HTTP 429 inside a call: the
  next run is the retry.
- Grants.gov is a public API with no key: keep scans to one paged
  search per profile keyword, and never scan without keywords.

## Layout

- `cmd/samgov-scanner/`, `cmd/michigan-scanner/`,
  `cmd/grants-intel/`: one binary per server; each is the MCP stdio
  server by default and the scan CLI under its `scan` subcommand.
  The CLI calls the same `RunScan` the MCP `scan_new` tool calls;
  do not fork the logic.
- `internal/samgov/` (client, transport, scan), `internal/michigan/`
  (Source interface, shipped source, scan), `internal/grants/`
  (client, scan): per-source code.
- `internal/profile/` (shared JSON filter profile), `internal/ledger/`
  (shared seen ledger), `internal/digest/` (shared digest shape),
  `internal/mcpx/` (MCP plumbing over the official Go SDK),
  `internal/apierrors/` (the `{error, message}` contract),
  `internal/version/` (the version stamp).
- `examples/`: example filter profiles. `skills/`: one agent skill
  file per server. `data/`: local seen ledgers (gitignored).
