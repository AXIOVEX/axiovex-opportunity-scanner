# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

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
