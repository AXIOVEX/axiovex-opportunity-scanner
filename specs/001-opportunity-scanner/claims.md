# AEE Claims: Spec 001 Opportunity Scanner

Each claim carries a falsifier and at least one test case. Test IDs map to
`tests/test_scanner.py` in the project.

Go port (2026-12-28, third amendment): the test cases were ported to
Go with the same TC IDs. They now live in `internal/samgov`
(`client_test.go`, `transport_test.go`, `scan_test.go`),
`internal/profile/profile_test.go`, and `internal/ledger/ledger_test.go`.
The claim-to-test mapping below is unchanged except where an amendment
says otherwise.

## C-1: Dates convert and validate before any call

Claim: ISO input dates (`YYYY-MM-DD`) are converted to the API's
`MM/DD/YYYY` format, and a reversed range or a span over one year raises
`invalid_window` before any HTTP request is made.
Falsifier: a test feeds a reversed or over-wide window and observes an HTTP
call, or a valid ISO window produces a non-`MM/DD/YYYY` parameter.
Tests: TC-1a (conversion), TC-1b (reversed range), TC-1c (over one year).

## C-2: Parameters map to the API contract

Amended 2026-12-28 (second amendment): the original claim named the wire
parameters `naicsCode` and `pscCode`. The live API silently ignores both;
the documented v2 names are `ncode` (NAICS) and `ccode` (PSC). The claim
now reads:

Claim: `search_opportunities` builds exactly the API parameters the spec
names: `postedFrom`, `postedTo`, `limit`, `offset` always; `ncode`,
`ccode`, `typeOfSetAside`, `ptype`, `title`, `state` only when the matching
filter is set. `limit` is clamped to 1..1000. (The normalized notice shape
keeps its own `naicsCode` / `pscCode` field names; only the wire
parameters changed.)
Falsifier: a mocked transport captures a request whose parameters differ from
the expected map for a given input set.
Tests: TC-2a (full filter set), TC-2b (minimal), TC-2c (limit clamp).
Live corroboration 2026-12-28: `ncode=541611` with `ccode=R405` over 30
days returned 5 records, all `classificationCode` R405.

## C-3: The key only travels through the transport, and never lands anywhere

Amended 2026-12-28 (public release; see the amendment in spec.md). The
original claim allowed only the credential exchange. The amended claim:

Claim: the request URL is built only in `transport.py`. The transport
first asks `dynamic_credentials.url_with_surrogate_query_param` (credential
name `custom.sam-gov`, allowed host `api.sam.gov`) for a surrogate URL and
fetches exactly that URL when the exchange supplies one. Only when the
exchange cannot supply a surrogate does the transport fall back to the
`SAM_GOV_API_KEY` environment variable, placing its value in the `api_key`
query parameter. No other module reads that variable or builds an
`api_key` parameter, no code path reads a key from a file or an argument,
and the key value never appears in code, documentation, logs, test
fixtures, or the seen ledger.
Falsifier: with the exchange patched to return a sentinel URL and the
environment variable also set, a request goes to any URL but the sentinel;
or with the exchange failing and the variable set, the fetched URL lacks
the value or leaves `api.sam.gov`; or a source scan finds an environment
read of `SAM_GOV_API_KEY`, an `api_key=` construction, or a key-shaped
literal assignment in any module but the transport.
Tests: TC-3a (sentinel URL is the one fetched), TC-3b (source scan over the
package and the CLI, run in the test suite), TC-3c (environment route used
when the exchange is unavailable), TC-3d (connector preferred over the
environment), TC-3e (no route available maps to `credential_unavailable`
and fetches nothing).

Go port (2026-12-28): TC-3a now exercises the real exchange protocol
against a fake authd on a unix socket (the transport asks for the
`custom.sam-gov` credential and fetches the surrogate URL it is
given). TC-3b scans the Go sources under `internal/` and `cmd/`.
Added TC-3f: error text never carries the request URL. Go's
`*url.Error` embeds the URL, which holds the credential parameter;
the transport unwraps it before formatting a failure, so neither the
key nor the surrogate reaches a log through an error message.
Falsifier for TC-3f: a mocked transport failure whose error is a
`*url.Error` carrying the sentinel URL produces a scanner error
whose text contains `api_key` or the surrogate.

## C-4: Redirects are refused on authenticated requests

Claim: the transport opens requests with a redirect handler that raises
instead of following, so a redirect from `api.sam.gov` aborts the call.
Falsifier: the transport's opener follows a 3xx to a second host.
Tests: TC-4 (handler unit test).

## C-5: Pagination reads the full result set

Claim: when the API reports `totalRecords` above the number returned, the
client pages with `offset` steps of the page size until it holds every
record, and reports the true request count.
Falsifier: a two-page mocked response yields fewer than `totalRecords`
notices, or stops after page one.
Tests: TC-5.

## C-6: Multi-NAICS search merges and dedupes

Claim: searching with several NAICS codes issues one request per code and
returns each `noticeId` once.
Falsifier: overlapping mocked pages for two codes return a duplicate
`noticeId`.
Tests: TC-6.

## C-7: Scan dedupe against the ledger

Claim: `scan_new` returns a notice as new only when its `noticeId` is absent
from the ledger, and returns nothing for a notice whose record is unchanged.
Falsifier: a second identical scan returns the same notice again.
Tests: TC-7a (first scan all new), TC-7b (repeat scan empty).

## C-8: Ledger update-on-change

Claim: when a notice's `updatedDate` advances, or its normalized record hash
changes, the next scan returns it under `updated`, preserves its original
`firstSeen`, and rewrites its ledger line with the new `lastUpdated` and
`recordHash`.
Falsifier: a changed mocked notice is missing from `updated`, or its ledger
line keeps the old hash, or `firstSeen` moves.
Tests: TC-8a (updatedDate advance), TC-8b (hash-only change).

## C-9: Profile scan applies the profile's set-aside and type gates

Amended 2026-12-28: the standing set became a filter profile (see C-12);
the gates are the profile's, not constants.

Claim: a scan driven by a profile drops notices whose set-aside code is
not in the profile's kept set, and requests exactly the profile's notice
types. (The Axiovex profile keeps `SBA` and unrestricted, types o/k/r/p.)
Falsifier: under such a profile, a mocked notice with set-aside `8A`
appears in the scan output, or a captured request lacks `ptype=o,k,r,p`.
Tests: TC-9.

## C-10: Errors map to the spec's codes and never fall back

Claim: HTTP 429 maps to `rate_limited` with no retry, 401/403 to
`credential_rejected`, a surrogate failure to `credential_unavailable`, and
no error path issues an unauthenticated request.
Falsifier: a mocked 429 is retried, or any error path produces a request
without the exchange step.
Tests: TC-10a (429), TC-10b (401), TC-10c (surrogate failure).

## C-11: CLI and MCP share one code path

Claim: `bin/scan.py` calls the same `run_scan` function the MCP `scan_new`
tool calls, and prints the digest shape the spec defines.
Falsifier: the CLI implements its own fetch or filter logic, or its output
for a mocked scan lacks title, agency, NAICS, deadline, or link for a notice.
Tests: TC-11 (digest rendering over a fabricated scan result).

Go port (2026-12-28): the CLI is now the `scan` subcommand of the
`samgov-scanner` binary; it calls the same `RunScan` in
`internal/samgov` as the `scan_new` tool. The claim and TC-11 stand,
with the digest rendered by `RenderDigest` over a fabricated result.

## C-12: Filter profiles load, validate, and default to no filters

Added 2026-12-28 (public release amendment).

Claim: a profile JSON file loads into a FilterProfile with its fields
intact (the shipped Axiovex example carries nine NAICS codes including
541611, nine PSC codes, kept set-asides {`SBA`, unrestricted}, and notice
types o/k/r/p); an unknown field, a mistyped field, a missing file, or
malformed JSON raises `invalid_profile` before any API call; and with no
profile configured, a scan makes one unfiltered pull (no `ncode`, no
`ptype`) and keeps every set-aside. (Parameter name corrected 2026-12-28:
the wire name is `ncode`, per amended C-2.)
Falsifier: the example profile loads with a field missing or altered; an
invalid profile is accepted; or a default scan sends a filter parameter or
drops a notice for its set-aside.
Tests: TC-12a (example profile shape), TC-12b (default profile keeps
everything), TC-12c (invalid profiles rejected), TC-12d (default-profile
scan is unfiltered).

## C-13: Scan guards drop off-profile records; agency comes from fullParentPathName

Added 2026-12-28 (second amendment; see spec.md). Born of the first live
scan, where the API silently ignored the misnamed NAICS parameter and
returned the whole board.

Claim: in the scan path (`run_scan`), a returned record is dropped before
the set-aside gate and the ledger when (a) the active profile names NAICS
codes and neither the record's `naicsCode` nor any entry of its
`naicsCodes` list is in the profile's set, or (b) the active profile
names notice types and the record's display `type` is not one of the
display names those codes map to in `filters.py` (`o` Solicitation, `k`
Combined Synopsis/Solicitation, `r` Sources Sought, `p` Presolicitation,
matched case-insensitively). A profile naming no NAICS codes or no notice
types guards on neither. Separately, the normalizer derives `agency` from
the first two dot-separated segments of `fullParentPathName`,
title-cased, and falls back to the department / sub-tier join when the
path is absent.
Falsifier: a mocked per-NAICS pull containing an off-profile NAICS record
or an off-profile type (for example Award Notice under an o/k/r/p
profile) appears in the scan's new/updated lists or in the ledger; or a
record carrying `fullParentPathName` normalizes to an agency that is not
its first two path segments.
Tests: TC-13a (mixed-NAICS pull is guarded, including the `naicsCodes`
list route), TC-13b (off-profile display types are dropped), TC-13c
(agency derivation from `fullParentPathName`, plus the fallback).
