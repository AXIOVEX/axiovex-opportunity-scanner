---
name: michigan-opportunity-scanner
description: Use when checking State of Michigan contract opportunities (SIGMA VSS) for a standing profile, or when asked what Michigan state solicitations are new. The server currently reports route_unavailable; use this skill to report that state correctly.
---

# Michigan Opportunity Scanner

This skill covers the `michigan-scanner` MCP server (Go binary, spec
002 of the Axiovex Opportunity Scanner suite): the Michigan
counterpart of the SAM.gov scanner, with the same profile, ledger,
and digest pattern.

## Current state: route_unavailable

There is no lawful programmatic public route to Michigan
solicitations today. SIGMA VSS, the state's system of record, has
no public API or feed; its public search is a stateful proprietary
web UI; the michigan.gov Vendor Opportunity Dashboard is a Power BI
embed with no supported data API; MITN/BidNet gates detail behind
registration. The server's shipped source therefore returns a
`route_unavailable` error from every call, carrying that finding.

When you use this server:

- A `route_unavailable` result is the designed, expected state —
  report it as "no lawful programmatic route exists yet (spec
  002)", never as "no Michigan opportunities" and never as an
  empty scan.
- Do not work around it: no scraping SIGMA, no automating its web
  UI, no using Axiovex's vendor login (Vendor Code VS0394396), and
  no third-party aggregator that gates or scrapes. The practical
  channel today is SIGMA's own solicitation notification emails to
  the vendor contact, which live outside this server.
- If a lawful route appears (an official Michigan feed or dataset,
  or a licensed API), it lands as a new `Source` implementation in
  spec 002 with no change to the tools or this skill's workflows.

## Tools (when a route exists)

- `scan_new` — the standing watch: profile scan, ledger dedupe,
  returns only new and updated solicitations. Profile from
  `profile_path`, `MICHIGAN_SCANNER_PROFILE`, or the CLI
  `--profile` flag.
- `search_opportunities` — ad hoc keyword / commodity-code search;
  does not touch the ledger.
- `get_opportunity` — one solicitation by ID.

## The profile

The shipped example (`examples/axiovex-michigan-profile.json`) is
**provisional**: keyword-based, mapped from Axiovex's SAM service
lines, and marked PROVISIONAL in its name, because Axiovex's
registered SIGMA commodity-code selections exist in no written
record. Never describe its keywords as registered SIGMA commodity
codes. Once the codes are confirmed on the live vendor record, the
profile is replaced and the marker dropped.

## Ledger semantics

Same as the suite's: `data/michigan-ledger.jsonl`, keyed by
solicitation ID; new on first sight, updated when the record hash
changes, `firstSeen` never moves. A scan reporting everything as
new almost always means a fresh ledger, not a flood — say so.
