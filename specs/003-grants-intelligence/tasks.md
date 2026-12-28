# Tasks: Spec 003 Grants Intelligence Server

Build date: 2026-12-28. Verification scoped to this spec's tests
plus the shared packages' suites (the test-scoping rule).

## Build

- [x] T1. API verification (live, 2026-12-28): `search2` probed
  with keyword "workforce development", statuses posted|forecasted
  — errorcode 0, hitCount 826, hit shape recorded in plan.md.
  `fetchOpportunity` probed twice; the detail backend answered
  with its "backend server not available" payload both times, so
  the client maps that shape to `upstream_error` (plan.md).
- [x] T2. `internal/grants`: Poster seam, Client (search body,
  normalization, pagination, detail fetch), Record, RunScan with
  the agency and status guards over the shared ledger, and the
  digest renderer carrying the standing intelligence-only note.
- [x] T3. `cmd/grants-intel`: MCP stdio server
  (search_opportunities, get_opportunity, scan_new) plus the
  `scan` CLI subcommand over the same RunScan; the hard rule is in
  the server instructions and every tool description;
  `--version` stamp from internal/version.
- [x] T4. Example profile at examples/axiovex-grants-profile.json
  (six keywords across Axiovex's research and workforce lines,
  statuses posted + forecasted), named "(intelligence only)".
- [x] T5. Tests: TC-G1a (digest note), TC-G2a–G2d (body shape,
  normalization, pagination, errorcode), TC-G3 (guards, dedupe,
  hash update, firstSeen), TC-G4 (keyword-less rejection), TC-G5a–c
  (detail unavailable / not found / returned). All passed in the
  suite run `go test ./...` (45 tests across the repo).

## Verification (2026-12-28)

- [x] V1. MCP smoke test: the server lists search_opportunities,
  get_opportunity, and scan_new (TC-G1b).
- [x] V2. Live scan: `dist/grants-intel scan --profile
  examples/axiovex-grants-profile.json` — 916 opportunities matched
  across the six keywords, 916 new on the first scan, digest opened
  with the standing note. Ledger: data/grants-ledger.jsonl, 916
  entries.
- [x] V3. Live detail probes: fetchOpportunity returned the
  backend-unavailable payload at verification time; recorded as the
  honest state of that endpoint, not worked around.

## Open

- [ ] O1. When the Grants.gov detail backend is healthy, re-probe
  `get_opportunity` live and record the result here. (No action
  needed in code: the success path already returns the detail as
  received.)
