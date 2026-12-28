# Plan: Spec 001 Opportunity Scanner

## Amendment 2026-12-28 (Go port; three-server suite)

The scanner is rewritten in Go and this repo becomes a three-server
suite (specs 001, 002, 003). Layout:

- `cmd/samgov-scanner`, `cmd/michigan-scanner`, `cmd/grants-intel`:
  one binary per server; each is an MCP stdio server by default and a
  scan CLI under its `scan` subcommand.
- `internal/samgov`: the ported client, transport, and scan path.
  The transport speaks the connector credential exchange natively
  (authd over its unix socket) with the `SAM_GOV_API_KEY` fallback.
- `internal/profile`, `internal/ledger`, `internal/digest`: the
  shared profile schema, seen ledger (same on-disk format as the
  Python build), and digest renderer, used by all three servers.
- `internal/mcpx`: the thin MCP layer over the official Go SDK.
- `internal/version`: the suite version stamp (0.2.0).

Language rationale (owner ruling, 2026-12-28): Go — I/O-bound HTTP +
JSON + a local ledger; single static binaries with zero runtime
dependencies; the official MCP Go SDK; Rust + PyO3 would double the
build and packaging surface for no measurable gain, and a Python
runtime dependency is the install friction the binaries remove. The
sections below describe the Python slice-1 design; where they
conflict with this amendment, the amendment governs. The Python
implementation remains at tags v0.1.0/v0.1.1.

## Amendment 2026-12-28 (public release)

The scanner is published as a public open-source repo (AXIOVEX org) at
version 0.1.0. What changed against the design below: `filters.py` now
holds filter profiles (JSON-loaded configuration with a documented
schema) instead of the baked-in standing set, which ships as
`examples/axiovex-profile.json`, and the default profile applies no
filters; `transport.py` gained the standalone `SAM_GOV_API_KEY`
environment route as a fallback when the connector exchange is
unavailable (the exchange remains the default when available); packaging
moved to `pyproject.toml` (semver, the `mcp==1.30.0` pin, a console entry
point); and the repo gained the standard public scaffolding (MIT LICENSE,
CHANGELOG, AGENTS.md, CONTRIBUTING, SECURITY, agent skill file, GitHub
templates, CI workflow). The sections below describe slice 1 as built;
where they say "standing set" or "credential exchange only," this
amendment and the matching amendment in spec.md govern.

## Architecture

One Python package, `src/samgov_scanner/`, standard library only for the
core, so the CLI and the tests run anywhere Python 3.12 does. The MCP layer
is the only part that needs the `mcp` SDK, and it is a thin wrapper.

- `filters.py`: the standing filter set as data (NAICS, PSCs, set-asides,
  notice types), transcribed from the SAM.gov governance record. Single
  place to amend when the registration changes.
- `client.py`: window validation and date conversion, API parameter
  building, pagination, response normalization, error mapping. Takes a
  `fetch` callable so tests inject a mock and production injects the real
  transport.
- `transport.py`: the only module that touches the network or the
  credential. Builds the URL through
  `dynamic_credentials.url_with_surrogate_query_param`
  (`custom.sam-gov`, host `api.sam.gov` only), fetches with `urllib` and a
  no-redirect handler, maps HTTP status to the spec's error codes.
- `ledger.py`: seen-ledger load, change detection (updatedDate, then record
  hash), and atomic write-back.
- `scan.py`: `run_scan`, the shared code path. Standing-set pulls, set-aside
  gate, dedupe, ledger compare and update, result assembly. Also
  `render_digest` for the CLI report shape.
- `server.py`: FastMCP stdio server exposing the three tools as thin calls
  into `client` and `scan`.
- `bin/scan.py`: CLI wrapper over `run_scan`. Prints the digest, exits 0 on
  success (including an empty scan), 2 on a scanner error.
- `bin/run-server.sh`: launches the MCP server (Python from
  `$SAMGOV_SCANNER_PYTHON`, else `python3` on PATH).

## Key handling

The SAM.gov API key is a registered credential on the `custom.sam-gov`
connection, placed as the `api_key` query parameter. Code holds only the
surrogate the exchange returns. Nothing about the key is stored in this
repo, the connector doc, or any log. The connection itself is registered
through the host's secure credential flow, which ran in parallel with
this build; until the owner saves the key, every live call fails closed
with `credential_unavailable`, which the tests exercise through the
mocked exchange.

## Rate discipline

- Standing scan: 9 NAICS codes, one request each at `limit=1000`, plus
  pagination only when a single code returns over 1,000 active notices in
  the window. Expected steady state: 9 requests per scan.
- Budget: 1,000 requests/day on the entity-role key tier. A weekday scan
  uses about 1 percent of it. Ad hoc `search_opportunities` calls are the
  operator's responsibility; the tool clamps `limit` and never loops
  unbounded (pagination stops at the API's reported `totalRecords`).

## State leg (design only, later slice)

Superseded 2026-12-28: the state leg is now spec 002
(`specs/002-michigan-scanner/`), which records the route research and
the shipped skeleton. The design recorded below is what slice 1
carried; spec 002 governs.

Michigan SIGMA VSS publishes no public API, so there is nothing to wrap in
an MCP tool. The recorded design for the state slice, when the owner orders
it:

1. SIGMA solicitation notifications: Axiovex's SIGMA vendor record
   (Vendor Code VS0394396) can carry commodity-code selections, and SIGMA
   emails matching solicitation notices to the vendor contact. The scanner
   side of this leg is a mailbox watch on those notices, not a scraper.
   Confirming the commodity-code selections on the live SIGMA record is an
   owner-session step in SIGMA, recorded as open since 2026-12-24.
2. Public bid-board check: SIGMA's public solicitation search is a web
   surface. A periodic read of it is a browser task, not an API client, and
   needs its own slice with its own claims before anything is built.

Neither is built in slice 1. The federal MCP server's shape leaves room for
a `scan_state` tool later without changing the federal tools.

## Scheduling (future, not part of this build)

A weekday cron can run `bin/scan.py --days 3` (overlap so a missed day does
not drop a notice) and deliver stdout to the Axiovex Systems chat. Creating
that cron is a separate owner-visible step after the key is live and one
manual scan has been verified.

## Verification for slice 1

- Unit tests with mocked HTTP and a mocked credential exchange cover every
  claim in claims.md. Scope: this project's tests only, per the test
  scoping rule.
- The MCP server is smoke-tested locally: the venv server starts, lists the
  three tools over stdio, and `scan_new` against the mocked transport is
  covered by the unit tests (the live tool path needs the key).
- The live SAM.gov call is UNTESTED until the owner saves the API key
  through the secure flow. First live verification after that: one
  `search_opportunities` call for NAICS 541611 over a 7-day window,
  checked against the same search run by hand on sam.gov.
