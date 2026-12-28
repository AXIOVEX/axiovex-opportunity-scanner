# Spec 003: Grants Intelligence Server

Status: built and live-verified 2026-12-28
Owner approval: Tristen Pierson, 2026-12-28, Axiovex Systems chat
("Keep the SAM scanner procurement-only (recommended)" for the SAM
server, and a separate grants-intelligence MCP server ordered the
same morning)
Tier: 2, software without UI. No wireframes.

## Purpose

Give Axiovex Systems, LLC visibility into federal grant
opportunities relevant to its research and workforce programs, so a
human can judge what the funding landscape looks like — which
agencies fund what, on what cycles, at what scale — without the
tool ever touching an application.

## The hard rule (product law for this server)

**This server is intelligence only: visibility and research. It
never submits, starts, or prepares a grant application, and nothing
in it may present Axiovex Systems, LLC as a grant applicant.**

Axiovex's SAM.gov registration carries a Financial Assistance
Response of **No**: Axiovex does not seek federal grants or
financial assistance. This server exists because the owner ordered
a separate grants-intelligence tool after ruling the SAM.gov
scanner (spec 001) procurement-only; it does not change Axiovex's
registration posture, and no output of this server may be read as
Axiovex applying, intending to apply, or being positioned as an
applicant. The rule is stated in the server's README section, in
its tool descriptions, in every scan digest, and here.

## Scope

### In scope

- An MCP server (Go, stdio, `cmd/grants-intel`) exposing
  `search_opportunities`, `get_opportunity`, and `scan_new`, plus a
  `scan` CLI subcommand on the same binary and code path.
- Data source: the Grants.gov public search API — the same public
  endpoint the Grants.gov website's own search uses
  (`POST https://api.grants.gov/v1/api/search2`), verified live on
  2026-12-28. It is unauthenticated and public; the server holds no
  credential of any kind.
- A detail fetch (`POST https://api.grants.gov/v1/api/fetchOpportunity`)
  behind `get_opportunity`. Note (verified 2026-12-28): the detail
  backend was unavailable at verification time ("No response
  received ... backend server not available"), so `get_opportunity`
  maps that payload to `upstream_error`; search and scan do not
  depend on it.
- Filters from the shared JSON profile (`internal/profile`):
  `keywords` (required for a scan — Grants.gov search is
  keyword-driven), plus `opp_statuses` (default `posted` +
  `forecasted`), `eligibilities`, `agencies`,
  `funding_categories`, and `funding_instruments`, sent in the
  request body in the API's pipe-joined shape.
- Client-side guards in the scan path: a hit is dropped before the
  ledger when the profile names agencies and the hit's agency is
  not among them, or when the hit's status is outside the profile's
  statuses.
- The shared seen ledger (`internal/ledger`, default
  `data/grants-ledger.jsonl`) and the shared digest shape, so its
  output composes with specs 001 and 002.

### Out of scope

- Any application action: no drafting, preparing, starting,
  submitting, or tracking of a grant application, and no interface
  that implies one. (The hard rule above.)
- Any authenticated Grants.gov or SAM.gov access, and any use of
  the SAM.gov API or its key (spec 001's transport is not reused;
  this server holds no credential).
- Scoring, ranking, eligibility advice, or fit judgments about
  Axiovex. The server reports opportunities; humans judge.
- Sending any message or email. The CLI prints a digest to stdout
  only.

## Contracts

### Normalized grant record

```json
{
  "id": "string (Grants.gov numeric id, as a string)",
  "number": "string (opportunity number)",
  "title": "string",
  "agency": "string (agency code)",
  "agencyName": "string",
  "status": "string (posted | forecasted | ...)",
  "openDate": "ISO date string or null (converted from the API's MM/DD/YYYY)",
  "closeDate": "ISO date string or null",
  "docType": "string",
  "cfdaList": ["string"],
  "uiLink": "https://www.grants.gov/search-results-detail/<id>"
}
```

### MCP tool: search_opportunities

Inputs: `keyword` (string, required), `opp_statuses` (array,
optional), `rows` (optional, default 25), `start_record`
(optional). Output: `{returned, hitCount, records}` of normalized
records, or an error object.

### MCP tool: get_opportunity

Input: `id` (number, required). Output: the detail record as
returned by Grants.gov, or a `not_found` / `upstream_error` error
object. Research use only (see the hard rule).

### MCP tool: scan_new

Input: `profile_path` (optional; else the `GRANTS_INTEL_PROFILE`
environment variable, else the default profile — which has no
keywords and so fails with `invalid_profile`, per G-4 below).
Behavior: one search per profile keyword, paging at 100 rows per
request;
client-side agency and status guards; ledger comparison (new when
the ID is absent, updated when the normalized record's hash
changes — Grants.gov search hits carry no updated stamp, so
classification is hash-based); atomic ledger write-back when
anything changed; result `{profile, guardDropped, totalFetched,
newCount, updatedCount, new, updated}`.

A profile with no keywords fails with `invalid_profile`: a
keyword-less grants scan would pull the entire federal grants
corpus, which is neither useful intelligence nor polite use of a
public API.

### Seen ledger

`data/grants-ledger.jsonl`, the shared ledger format (the Grants.gov
ID in the `noticeId` field, `firstSeen`, `recordHash`, `title`,
`responseDeadLine` from the hit's close date). `firstSeen` never
moves.

### Error behavior

Failures surface as `{error, message}` from the tools and as exit
code 2 with the same text on stderr from the CLI.

- `invalid_profile`: profile missing, unreadable, invalid,
  mistyped, or (for a scan) keyword-less. Raised before any request.
- `invalid_request`: a tool call missing its keyword or ID.
- `upstream_error`: Grants.gov answered with a nonzero error code,
  an HTTP failure, or its detail backend reported itself
  unavailable.
- `bad_response`: Grants.gov answered in an unexpected shape.
- `not_found` (get_opportunity only): no opportunity with that ID.

### Scan report shape (CLI digest)

The shared digest shape (spec 001), preceded by the standing note:
"Grants intelligence only: this report is for visibility and
research. It is not an application, and Axiovex Systems, LLC does
not apply for grants through this tool." Each record prints title,
opportunity number, agency, status, open and close dates, and the
Grants.gov link.

## Governance constraints carried into this build

- The hard rule above governs every surface: README, spec, tool
  descriptions, digest. If a future change would make this server
  look like an application tool, it is out of scope by definition.
- Public, unauthenticated data only. No credential is read, held,
  or sent by this server.
- Axiovex's SAM.gov registration is unchanged by this server:
  Financial Assistance Response No, procurement focus per the
  governance record.
