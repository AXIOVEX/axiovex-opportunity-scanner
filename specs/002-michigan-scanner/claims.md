# AEE Claims: Spec 002 Michigan Opportunity Scanner

Each claim carries a falsifier and at least one test case. Test IDs
map to `internal/michigan/michigan_test.go` unless noted.

## M-1: The shipped source never scrapes; it answers route_unavailable

Claim: `SigmaSource.Search` and `SigmaSource.Fetch` make no network
call and always return a `route_unavailable` error carrying the
route finding, and a scan over the shipped source surfaces that
error unchanged (exit 2 from the CLI; an error object, not a
protocol error, from the tools).
Falsifier: any code path in `internal/michigan` opens a connection
to sigma.michigan.gov or any other host, or a scan over
`SigmaSource` returns records or an empty success.
Tests: TC-M1 (shipped source returns `route_unavailable` from both
methods and from `RunScan`). The no-network half is by
construction: the package holds no HTTP client at all, which the
TC-3b-style source scan in spec 001's suite corroborates for the
credential invariant; reviewers verify the absence directly.

## M-2: Scan guards drop off-profile records before the ledger

Claim: in `RunScan`, a record is dropped before the ledger when the
profile names commodity codes and the record carries none of them,
or when the profile names keywords and none appears
(case-insensitively) in the record's title or description. The scan
result reports the dropped count as `guardDropped`.
Falsifier: a fixture record outside the profile's keywords or
commodity codes appears in the scan's new/updated lists or in the
ledger.
Tests: TC-M2a (keyword guard), TC-M2b (commodity-code guard).

## M-3: Ledger semantics match the suite

Claim: a Michigan scan reports a record as new only when its ID is
absent from the ledger, as updated when its normalized record hash
changes, and otherwise stays silent; `firstSeen` never moves; the
ledger is written back atomically in the shared format.
Falsifier: a repeat fixture scan re-reports a record, or a changed
record is not reported as updated, or `firstSeen` moves.
Tests: TC-M3 (first scan new, repeat scan empty, in
`michigan_test.go`; the shared ledger's own classification and
atomic-write behavior is proven by `internal/ledger` tests).

## M-4: The provisional profile is marked provisional and claims nothing

Claim: `examples/axiovex-michigan-profile.json` carries
"PROVISIONAL" in its name, is keyword-based, and contains no
commodity codes, because no SIGMA commodity-code selections exist
in Axiovex's workspace records (searched 2026-12-28). Nothing in the
server or docs presents the profile as Axiovex's registered SIGMA
codes.
Falsifier: the example profile contains a `commodity_codes` field
with entries, or any repo text describes its keywords as registered
SIGMA commodity codes.
Tests: TC-M4 (profile file shape, checked in
`internal/profile/profile_test.go` alongside TC-12a).
