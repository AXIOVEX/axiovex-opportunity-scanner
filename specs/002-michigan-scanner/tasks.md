# Tasks: Spec 002 Michigan Opportunity Scanner

Build date: 2026-12-28. Verification scoped to this spec's tests
plus the shared packages' suites (the test-scoping rule).

## Route research

- [x] R1. Researched the lawful programmatic public routes
  (2026-12-28): SIGMA VSS (stateful proprietary web UI protocol, no
  public API or feed), the michigan.gov Vendor Opportunity
  Dashboard (Power BI publish-to-web embed, no supported data API),
  michigan.gov Bid Proposals (awards, not solicitations), MITN /
  BidNet Direct (registration-gated detail, automation restricted
  by terms), state open-data portals (no solicitations dataset; no
  data.michigan.gov Socrata domain). Finding: no lawful
  programmatic public route exists today. Full record in plan.md.
- [x] R2. Looked for Axiovex's SIGMA commodity codes in the
  workspace records (the SAM governance record at
  ~/workspace/user/axiovex-sam-registration-governance.md and the
  SAM registration file): the records carry the federal NAICS/PSC
  set only; no SIGMA commodity-code selections exist there. The
  example profile ships provisional and keyword-based (spec.md).

## Build

- [x] T1. `internal/michigan`: normalized Record, Query, the Source
  interface, SigmaSource (route_unavailable, no network code in the
  package), RunScan with the keyword and commodity-code guards over
  the shared ledger, and the digest renderer.
- [x] T2. `cmd/michigan-scanner`: MCP stdio server
  (search_opportunities, get_opportunity, scan_new) plus the `scan`
  CLI subcommand over the same RunScan; `--version` stamp from
  internal/version.
- [x] T3. Provisional example profile at
  examples/axiovex-michigan-profile.json, marked PROVISIONAL in its
  name, keyword-mapped from the SAM service lines.
- [x] T4. Tests: TC-M1 (route_unavailable surfaces through RunScan),
  TC-M2a/TC-M2b (guards), TC-M3 (dedupe and update classification)
  in internal/michigan/michigan_test.go; TC-M4 (provisional profile
  shape) in internal/profile/profile_test.go. All passed in the
  suite run `go test ./...` (45 tests across the repo).

## Verification (2026-12-28)

- [x] V1. MCP smoke test: the server lists search_opportunities,
  get_opportunity, and scan_new; a search_opportunities call
  returns the route_unavailable error object (not a protocol
  error).
- [x] V2. Live check: `dist/michigan-scanner scan --profile
  examples/axiovex-michigan-profile.json` exits 2 with
  `route_unavailable` and the finding as its message. That is the
  designed live behavior until a lawful route exists; it is
  reported as such, never as an empty result.

## Open

- [ ] O1. Owner session in SIGMA: confirm the commodity-code
  selections on Axiovex's vendor record (Vendor Code VS0394396),
  then replace the provisional profile with the registered codes
  and drop the PROVISIONAL marker. (Owner step; the scanner cannot
  read the vendor record and must not try.)
- [ ] O2. If Michigan publishes an official feed or dataset, or a
  licensed API becomes available, implement it as a new Source with
  its own claims and tests in this spec; the tools, profile, and
  ledger do not change.
