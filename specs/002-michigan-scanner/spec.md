# Spec 002: Michigan Opportunity Scanner

Status: built 2026-12-28 as a complete server against a documented
Source interface; the shipped SIGMA source returns
`route_unavailable` because no lawful programmatic public route to
Michigan solicitations exists today (see plan.md for the research
finding)
Owner approval: Tristen Pierson, 2026-12-28, Axiovex Systems chat
("build me another MCP server specific for Michigan and Michigan
opportunities... all of these should be in same repo")
Tier: 2, software without UI. No wireframes.

## Purpose

Give Axiovex Systems, LLC the Michigan counterpart of the SAM.gov
scanner (spec 001): a standing watch over State of Michigan contract
opportunities matching its profile, surfaced exactly once (plus once
more when a solicitation changes), in the same profile / ledger /
digest shape so the two compose.

## Scope

### In scope

- An MCP server (Go, stdio, `cmd/michigan-scanner`) exposing
  `search_opportunities`, `get_opportunity`, and `scan_new`, plus a
  `scan` CLI subcommand on the same binary and code path.
- A `Source` interface (`internal/michigan`) that a Michigan data
  route implements: `Search(Query) ([]Record, error)` and
  `Fetch(id) (Record, error)`, where a Query carries the profile's
  keywords and commodity codes.
- The shared profile schema (`internal/profile`: `keywords`,
  `commodity_codes`), the shared seen ledger (`internal/ledger`,
  default `data/michigan-ledger.jsonl`), and the shared digest shape.
- Client-side guards in the scan path, as in spec 001 C-13: a record
  is dropped before the ledger when the profile names commodity
  codes and the record carries none of them, or when the profile
  names keywords and none appears in the record's title or
  description.
- A provisional Axiovex Michigan profile at
  `examples/axiovex-michigan-profile.json` (see below).

### Out of scope

- Any access to SIGMA VSS beyond a lawful programmatic public route.
  No authenticated scraping, no credential use, no bypassing access
  controls or bot checks, and no automating the SIGMA web UI or its
  proprietary page/action protocol.
- Grants or financial assistance (see spec 003 for the separate
  intelligence-only grants server; Axiovex's SAM.gov Financial
  Assistance Response is No).
- Bid/no-bid scoring, ranking, proposal drafting, or any submission
  action. Findings go to a human for every later step.
- Sending any message or email. The CLI prints a digest to stdout
  only.

## The route finding (summary; full record in plan.md)

Michigan state solicitations are published only in SIGMA Vendor Self
Service (VSS). Researched 2026-12-28: SIGMA VSS has no public API
and no public data feed; its public solicitation search (no login
needed for a human) is a stateful CGI Advantage "Sofia" web
application driven by a proprietary page/action JSON protocol — a
web UI, not an interface. The michigan.gov Vendor Opportunity
Dashboard is a Power BI publish-to-web embed with no supported data
API. MITN / BidNet Direct gates solicitation detail behind
registration and restricts automated access in its terms. Michigan
publishes no solicitations dataset on its open-data portals.

Under the constraints above, there is no lawful programmatic public
route today. The shipped `SigmaSource` therefore returns
`route_unavailable` from every call, with the finding as its
message. The server, profile, ledger, guards, digest, and tests are
complete and exercised against fixture sources; when a lawful route
appears (an official feed, a published dataset, or a licensed API),
it lands as a new `Source` implementation with no change to the
tools, the profile, or the ledger.

## Axiovex's Michigan position

Axiovex is a registered SIGMA vendor, Vendor Code VS0394396 (from
the SAM.gov / vendor governance record). That record holds no SIGMA
commodity-code selections: the workspace records searched on
2026-12-28 (the governance record and the SAM registration file)
carry the federal NAICS/PSC set only, and the SIGMA commodity-code
selections on the live vendor record were still an open
owner-session item at the time of the spec 001 build. The shipped
example profile is therefore **provisional**: keyword-based, mapped
from the SAM service lines (management consulting, information
technology, professional services, training, research and
development, organizational development, program management, data
analytics, artificial intelligence, cybersecurity), with no
commodity codes. It is marked provisional in its name and must be
replaced with the registered NIGP commodity-code selections once
those are confirmed on the live SIGMA record.

## Contracts

### Normalized Michigan record

```json
{
  "id": "string",
  "title": "string",
  "buyer": "string (department / agency)",
  "status": "string",
  "postedDate": "string or null",
  "responseDeadLine": "string or null",
  "commodityCodes": ["string"],
  "uiLink": "string",
  "description": "string"
}
```

### MCP tool: search_opportunities

Inputs: `keywords` (array of strings, optional), `commodity_codes`
(array of strings, optional). Output: `{returned, records}` of
normalized records, or an error object.

### MCP tool: get_opportunity

Input: `id` (string, required). Output: the normalized record, or a
`not_found` / `route_unavailable` error object.

### MCP tool: scan_new

Input: `profile_path` (optional; else the `MICHIGAN_SCANNER_PROFILE`
environment variable, else the default unfiltered profile).
Behavior mirrors spec 001's scan: query the Source with the
profile's keywords and commodity codes, apply the client-side
guards, compare against the seen ledger (new when the ID is absent,
updated when the normalized record's hash changes; Michigan records
carry no upstream updated stamp, so classification is hash-based),
write the ledger back atomically when anything changed, and return
`{profile, guardDropped, totalFetched, newCount, updatedCount, new,
updated}`.

### Seen ledger

`data/michigan-ledger.jsonl`, the shared ledger format (ID in the
`noticeId` field, `firstSeen`, `recordHash`, `title`,
`responseDeadLine`). `firstSeen` never moves.

### Error behavior

Failures surface as `{error, message}` from the tools and as exit
code 2 with the same text on stderr from the CLI.

- `route_unavailable`: the shipped source's standing answer until a
  lawful programmatic route exists. Its message is the finding.
- `invalid_profile`: a profile file is missing, unreadable, invalid,
  or mistyped. Raised before any source call.
- `not_found` (get_opportunity only): no solicitation with that ID.
- `upstream_error`, `bad_response`: a future Source's route failing
  or answering in an unexpected shape.

### Scan report shape (CLI digest)

The shared digest shape (spec 001): a header line (profile, matched
count, new and updated counts), then New and Updated sections; each
record prints title, buyer, commodity codes, status, response
deadline, and link.

## Governance constraints carried into this build

- Procurement only. No grants, no assistance listings (Financial
  Assistance Response: No).
- The scanner reads public notices only, through a lawful route,
  when one exists. It holds no SIGMA login and takes no action in
  SIGMA or anywhere else.
- No capability or code claims beyond Axiovex's registrations. The
  provisional profile claims nothing: it is a watch list, marked
  provisional until the registered commodity codes are confirmed.
