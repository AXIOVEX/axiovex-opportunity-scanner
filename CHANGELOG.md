# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.2.0] - 2026-12-28

The suite release: the repo is now a Go monorepo with three MCP
servers sharing profile, ledger, and digest packages.

### Added

- Michigan opportunity scanner (`cmd/michigan-scanner`, spec 002):
  the same profile / ledger / digest pattern for State of Michigan
  solicitations, built against a documented `Source` interface.
  Its shipped source returns `route_unavailable`: SIGMA VSS has no
  public API or feed, and this project does not scrape or automate
  web UIs. Spec 002's plan records the full route research. The
  example profile is provisional and keyword-based; Axiovex's
  registered SIGMA commodity codes are not in any written record.
- Grants-intelligence server (`cmd/grants-intel`, spec 003):
  searches the Grants.gov public search API (unauthenticated; no
  credential held) with keyword, status, eligibility, agency, and
  funding filters, the shared ledger, and a digest that opens with
  its standing note. Intelligence only: it never submits, starts,
  or prepares an application, and Axiovex's SAM.gov Financial
  Assistance Response is No.
- Per-server agent skill files under `skills/` (SAM.gov, Michigan,
  grants intelligence).
- Spec-kit + AEE packages for specs 002 and 003.

### Changed

- The SAM.gov scanner is rewritten in Go (`cmd/samgov-scanner` +
  `internal/samgov`) on the official MCP Go SDK, preserving the
  v0.1.1 behavior contract exactly: `ncode`/`ccode`/`ptype`
  parameters, agency derivation from `fullParentPathName`, the
  client-side NAICS and notice-type guards, the set-aside gate,
  and the error contract. Each server is now a single static
  binary that is both the MCP server and the scan CLI (the `scan`
  subcommand replaces `bin/scan.py`, with the same flags and
  semantics; the default ledger path is `data/seen-ledger.jsonl`
  relative to the working directory).
- The connector credential exchange is implemented natively in Go
  (authd over its unix socket); the `SAM_GOV_API_KEY` environment
  fallback is unchanged. The on-disk seen-ledger format is
  unchanged, so Python-era ledgers stay valid; the first Go scan
  reclassified its 36 known notices once as updated because the
  canonical record hash is computed over the Go normalized form,
  with every `firstSeen` preserved.
- The profile schema grew optional fields for the new servers
  (`keywords`, `commodity_codes`, `agencies`, `eligibilities`,
  `funding_categories`, `funding_instruments`, `opp_statuses`);
  unknown fields are still rejected.
- The suite version now lives in `internal/version`; the CI
  workflow runs Go build, vet, and tests.

### Fixed

- Transport error text can no longer carry the request URL: Go's
  `*url.Error` embeds it, and the URL holds the credential
  parameter. The transport unwraps URL errors before formatting a
  failure, and a regression test (TC-3f) pins the invariant. The
  production HTTP client also allows a 30-second TLS handshake
  (the default 10 seconds timed out on this API's egress path)
  inside its 60-second overall timeout.

### Removed

- The Python implementation: `src/`, `tests/`, `bin/`,
  `pyproject.toml`, and `requirements.txt` leave main. Version
  0.1.1 (tag `v0.1.1`) is the last Python release; the Python code
  stays reachable at tags `v0.1.0` and `v0.1.1`.

## [0.1.1] - 2026-12-28

### Fixed

- NAICS and PSC filters are now sent under the SAM.gov API's documented
  parameter names (`ncode` and `ccode`). Version 0.1.0 sent names the API
  silently ignores, so a filtered scan came back unfiltered.
- The agency shown for each notice is now derived from the record's
  `fullParentPathName` (first two segments, title-cased). Version 0.1.0
  read fields the search records do not carry, so every agency printed
  as not listed.
- Scans now re-check every returned record client-side against the
  profile's NAICS codes and notice types and drop anything off-profile,
  so a server-side filter failure can never flood a digest or the seen
  ledger again. Scan results report the dropped count as `guardDropped`.

## [0.1.0] - 2026-12-28

### Added

- MCP server (stdio) with three tools: `search_opportunities`,
  `get_opportunity`, and `scan_new`, wrapping the SAM.gov Get
  Opportunities API v2.
- CLI (`bin/scan.py`) sharing the `scan_new` code path, printing a
  plain-language digest for scheduled scans.
- Seen ledger (JSONL, keyed by `noticeId`): a notice is reported once when
  new and once more when its `updatedDate` advances or its record changes;
  `firstSeen` never moves; the ledger is written back atomically.
- Filter profiles as configuration: a documented JSON schema, no filters by
  default, and an example profile at `examples/axiovex-profile.json`.
- Two credential routes for the SAM.gov API key: the connector credential
  exchange (default when available) and the `SAM_GOV_API_KEY` environment
  variable for standalone use. The key never appears in code, docs, logs,
  arguments, test fixtures, or the ledger.
- Rate discipline: one wide pull per NAICS code at `limit=1000`, no retry
  on HTTP 429.
- Spec-kit + AEE package at `specs/001-opportunity-scanner/` (spec, plan,
  tasks, and claims with falsifiers and test cases).
- Test suite: 28 unit tests, all passing, with HTTP and credential access
  fully mocked.
- Project scaffolding: MIT license, README, CONTRIBUTING, SECURITY,
  AGENTS.md working rules, agent skill file, GitHub issue and pull request
  templates, and a CI workflow that runs the unit tests.
