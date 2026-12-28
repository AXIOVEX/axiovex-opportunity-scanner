# AEE Claims: Spec 003 Grants Intelligence Server

Each claim carries a falsifier and at least one test case. Test IDs
map to `internal/grants/grants_test.go`.

## G-1: Intelligence only, on every surface

Claim: the server exposes exactly three read tools
(`search_opportunities`, `get_opportunity`, `scan_new`); no tool
submits, starts, prepares, or tracks an application; the hard rule
is stated in the server instructions, every tool description, the
CLI digest, this spec, and the root README; and the server holds no
credential and makes no authenticated call.
Falsifier: a fourth tool exists, a tool description or surface
omits the intelligence-only rule, or the client sends any
credential or calls an authenticated endpoint.
Tests: TC-G1a (digest carries the standing note), TC-G1b (MCP
smoke test lists exactly the three tools — recorded in tasks.md,
not a unit test). The no-credential half is by construction: the
package reads no environment variable and sets no authorization
header; reviewers verify directly, as with spec 002's M-1.

## G-2: Search speaks the verified Grants.gov contract

Claim: a search POSTs to `/v1/api/search2` with the profile's
filters pipe-joined (`oppStatuses`, `eligibilities`, `agencies`,
`fundingCategories`, `fundingInstruments`), the keyword, and the
paging fields (`rows`, `startRecordNum`); hits normalize to the
spec record (agency code and name split, dates converted from
MM/DD/YYYY to ISO, `uiLink` built from the ID); a nonzero
`errorcode` maps to `upstream_error`; pagination walks
`startRecordNum` until the hit count is covered.
Falsifier: the request body sends a filter as a JSON array or with
another separator, a hit loses a spec field, or a two-page result
set returns only its first page.
Tests: TC-G2a (body shape), TC-G2b (normalization), TC-G2c
(pagination), TC-G2d (errorcode mapping).

## G-3: Scan guards and ledger semantics

Claim: a scan drops, before the ledger, any hit whose agency is
outside the profile's agencies or whose status is outside the
profile's statuses (reporting the count as `guardDropped`), reports
each kept hit exactly once (new on first sight, updated when its
normalized hash changes, silent otherwise), and preserves
`firstSeen`.
Falsifier: an off-profile hit reaches the new/updated lists or the
ledger, or a repeat scan re-reports a hit.
Tests: TC-G3 (agency guard, dedupe, hash-based update, firstSeen
preserved).

## G-4: A scan requires keywords

Claim: `RunScan` with a keyword-less profile fails with
`invalid_profile` before any request is made.
Falsifier: a keyword-less scan issues a search request.
Tests: TC-G4 (keyword-less profile rejected, zero poster calls).

## G-5: Detail fetch degrades honestly

Claim: `get_opportunity` returns the detail record when the
Grants.gov detail backend answers, maps the backend's
"not available" payload to `upstream_error` (never to a fabricated
record), and maps an empty detail to `not_found`.
Falsifier: the unavailable payload produces a record, or an
upstream failure is reported as a successful fetch.
Tests: TC-G5a (unavailable payload maps to `upstream_error`),
TC-G5b (empty detail maps to `not_found`), TC-G5c (a present detail
is returned as received).
