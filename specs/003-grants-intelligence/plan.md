# Plan: Spec 003 Grants Intelligence Server

## API verification (2026-12-28, live calls)

The Grants.gov website's search is backed by a public,
unauthenticated JSON API. Verified live from this machine:

- `POST https://api.grants.gov/v1/api/search2` with a JSON body:
  `keyword`, `oppStatuses`, `eligibilities`, `agencies`,
  `fundingCategories`, `fundingInstruments` (pipe-joined strings),
  `rows`, `startRecordNum`. A probe for keyword "workforce
  development" with `oppStatuses: "posted|forecasted"` returned
  `errorcode: 0` and `hitCount: 826`, with hits carrying `id`,
  `number`, `title`, `agencyCode`, `agency`, `openDate`,
  `closeDate` (MM/DD/YYYY), `oppStatus`, `docType`, and `cfdaList`.
- `POST https://api.grants.gov/v1/api/fetchOpportunity` with
  `{oppId}`: at both verification calls the service answered
  HTTP 200 with an error payload — "No response received from the
  Agency Services. Currently the backend server not available.
  Please try after some time." The detail backend was down, not the
  contract; the client maps that payload shape to `upstream_error`
  and returns the data object as received when the backend answers.
  Search and scan do not depend on the detail endpoint.

No key, account, or registration is involved. Rate posture: a scan
makes one paged search per profile keyword (100 rows per page);
the example profile's six keywords cost a handful of requests.

## Architecture

Mirrors spec 001's shape, sharing the suite's packages:

- `internal/grants`: `Poster` (the POST transport seam; production
  uses a plain 60-second HTTP client), `Client` (search body
  construction, response normalization, pagination, detail fetch),
  `Record`, `RunScan` (guards, ledger, result), `RenderDigest`
  (with the standing intelligence-only note).
- `internal/profile`: the shared profile; grants uses `keywords`,
  `opp_statuses`, `eligibilities`, `agencies`,
  `funding_categories`, `funding_instruments`.
- `internal/ledger`: the shared seen ledger, default file
  `data/grants-ledger.jsonl`.
- `cmd/grants-intel`: MCP stdio server (`search_opportunities`,
  `get_opportunity`, `scan_new`) plus the `scan` CLI subcommand,
  both over `RunScan`. Every tool description carries the hard
  rule (intelligence only; Axiovex is not an applicant).

## First live run (2026-12-28)

`dist/grants-intel scan --profile examples/axiovex-grants-profile.json`
completed in about 15 seconds: 916 opportunities matched across the
profile's six keywords (workforce development, apprenticeship,
manufacturing extension, artificial intelligence, cybersecurity
workforce, small business innovation), all 916 ledgered as new on
the first scan, digest rendered with the standing note. The ledger
now stands at 916 entries; later scans report only changes.

## Verification

- Unit tests (`internal/grants/grants_test.go`): request-body
  shape (pipe-joined filters, paging fields), hit normalization,
  pagination across pages, nonzero-errorcode mapping, the agency
  and status guards with ledger dedupe and hash-based updates, the
  keyword-less profile rejection, the detail-backend-unavailable
  mapping, and the digest's standing note.
- MCP smoke test: the server lists its three tools.
- Live: the first run above (search and scan), plus the two detail
  probes recorded in the API verification.
