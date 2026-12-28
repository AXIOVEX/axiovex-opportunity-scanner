# Spec 001: Axiovex Contract Opportunity Scanner

Status: slice 1 built 2026-12-28 (federal leg, code complete, live call UNTESTED pending API key); public release 0.1.0 prepared 2026-12-28; live-verified after the key landed and fixed at 0.1.1 the same day (see Amendments)
Owner approval: Tristen Pierson, 2026-12-28, Axiovex Systems chat ("Build our own MCP scanner on the official API (recommended)"); public open-source release ordered the same day ("Add this MCP server to Axiovex repo with it properly scaffolded and made public...")
Tier: 2, software without UI. No wireframes.

## Purpose

Give Axiovex Systems, LLC a standing ability to scan for federal contract
opportunities that match its registered SAM.gov profile, and to surface each
matching opportunity exactly once (plus once more when the notice materially
changes). The scanner is an MCP server plus a CLI that shares one code path.

## Scope

### In scope, slice 1 (this spec)

- Federal leg only: SAM.gov Get Opportunities API v2,
  `GET https://api.sam.gov/opportunities/v2/search`.
- An MCP server (Python, stdio) exposing `search_opportunities`,
  `get_opportunity`, and `scan_new`.
- A seen ledger (JSONL) that dedupes notices by `noticeId`.
- A CLI (`bin/scan.py`) that runs the same scan as `scan_new` and prints a
  plain-language digest, so a scheduled job can run it without MCP.
- A standing filter set to scan against. As built in slice 1 this was the
  Axiovex set baked in as data; the 2026-12-28 public-release amendment
  (below) generalizes it into configuration: a JSON filter profile loaded
  by path, no filters by default, with the Axiovex set shipped as
  `examples/axiovex-profile.json`.

### Out of scope, slice 1

- Michigan SIGMA state leg. SIGMA VSS has no public API. The state leg is
  design only in this spec (see plan.md): the SIGMA solicitation-notification
  route keyed to Axiovex's registered commodity codes, and a future public
  bid-board check, are a later slice. No scraping is built or run in slice 1.
- Florida or any other state marketplace.
- Grants and financial assistance of any kind. Axiovex's SAM.gov Financial
  Assistance Response is No. The scanner covers procurement opportunities
  only and must never query assistance listings.
- Bid/no-bid scoring, ranking, proposal drafting, or any submission action.
  The scanner reports notices. Every later step stays with the owner.
- Sending any message or email. The CLI prints a digest to stdout only.

## Standing filter set (data of record)

As amended 2026-12-28, this set lives in `examples/axiovex-profile.json`
and is one profile among any a caller may supply; the code defaults to no
filters when no profile is configured. The set itself is unchanged:

NAICS codes (nine, as registered; 541611 is primary):

518210, 541511, 541512, 541519, 541611, 541612, 541715, 541720, 611430

PSC codes (nine, as registered):

AF22, DA01, DJ01, R405, R408, R410, R702, U008, U012

Set-asides kept: total small business set-aside (API code `SBA`) and
unrestricted notices (no set-aside code on the notice). Notices carrying any
other set-aside code are dropped client-side.

Notice types kept (API `ptype` codes):

- `o` solicitation
- `k` combined synopsis/solicitation
- `r` sources sought
- `p` presolicitation

## Contracts

### MCP tool: search_opportunities

Inputs (all dates accepted as ISO `YYYY-MM-DD`, converted to `MM/DD/YYYY`
before the call):

- `posted_from` (string, required), `posted_to` (string, required)
- `naics_codes` (array of strings, optional): one API request per code,
  results merged and deduped by `noticeId`
- `psc_code` (string, optional)
- `set_aside` (string, optional): one API `typeOfSetAside` code
- `notice_types` (array of strings, optional): joined into one `ptype` value
- `keyword` (string, optional): sent as the API `title` parameter
- `state` (string, optional): place-of-performance state code
- `limit` (integer, optional, default 100, clamped to 1..1000)
- `offset` (integer, optional, default 0)

Output: a JSON object `{totalRecords, returned, notices}` where each notice
is the normalized notice shape below.

### MCP tool: get_opportunity

Input: `notice_id` (string, required). Calls the search endpoint with the
`noticeid` parameter over a one-year posted window ending today.
Output: the single normalized notice, or a `not_found` error object.

### MCP tool: scan_new

Inputs: `posted_from`, `posted_to` (optional ISO dates), `days` (integer,
default 7), `profile_path` (optional, added by the 2026-12-28 amendment).
With no dates, the window is the last `days` days ending today. The filter
profile comes from `profile_path`, else the `SAMGOV_SCANNER_PROFILE`
environment variable, else the default unfiltered profile.
Behavior:

1. For each NAICS code in the profile, one wide pull (`limit=1000`, the
   profile's notice types, no set-aside parameter), paging with `offset`
   while the API reports more records. A profile with no NAICS codes makes
   one unfiltered pull.
2. Drop notices the profile's set-aside gate does not keep (for the
   Axiovex profile: a code that is neither `SBA` nor empty).
3. Normalize and dedupe by `noticeId`.
4. Compare against the seen ledger. A notice is **new** when its `noticeId`
   is absent from the ledger. It is **updated** when its `noticeId` is
   present and either its `updatedDate` (when the API supplies one) is later
   than the ledger's `lastUpdated`, or the SHA-256 hash of its normalized
   record differs from the ledger's `recordHash`.
5. Append new ledger lines and replace changed lines, then write the ledger
   back atomically (temp file plus rename), one line per notice, sorted by
   `noticeId`.
6. Return `{window, requestsUsed, totalFetched, newCount, updatedCount, new,
   updated}` with `new` and `updated` holding normalized notices.

### Normalized notice shape

```json
{
  "noticeId": "string",
  "title": "string",
  "solicitationNumber": "string or null",
  "agency": "string (department / sub-tier joined)",
  "type": "string (API type label)",
  "typeOfSetAside": "string or null",
  "naicsCode": "string or null",
  "pscCode": "string or null (from API classificationCode)",
  "postedDate": "string",
  "updatedDate": "string or null",
  "responseDeadLine": "string or null",
  "state": "string or null",
  "active": "boolean or null",
  "uiLink": "string"
}
```

### Seen ledger format

File: `data/seen-ledger.jsonl` in the project (created on first scan).
One JSON object per line:

```json
{"noticeId": "...", "firstSeen": "YYYY-MM-DD", "lastUpdated": "string or null", "recordHash": "sha256 hex", "title": "...", "responseDeadLine": "... or null"}
```

`firstSeen` is the local date the notice first entered the ledger and never
changes for that notice. `lastUpdated` is the notice's `updatedDate` when the
API supplies one, else its `postedDate`.

### SAM.gov API handling

- Endpoint host is `api.sam.gov` only, over HTTPS, redirects disabled.
- The API key reaches the request only inside the transport, by one of two
  routes (see the transport amendment in Amendments): the registered
  `custom.sam-gov` connector credential exchange
  (`dynamic_credentials.url_with_surrogate_query_param` places the
  surrogate in the `api_key` query parameter and the host swaps in the
  real key on approved egress), which is the Axiovex deployment route and
  the default when available; or, for standalone use, the `SAM_GOV_API_KEY`
  environment variable. The key is never read from a file or a tool
  argument, and never appears in code, docs, logs, test fixtures, or the
  ledger.
- Required API parameters on every search: `postedFrom`, `postedTo`
  (`MM/DD/YYYY`, span at most one year), `limit`, `offset`.
- Rate discipline: one wide pull per NAICS code per scan at `limit=1000`.
  A full standing-set scan is 9 requests plus any pagination, far inside the
  1,000 requests/day entity-role budget.

### Error behavior

All failures surface as a JSON error object `{error: <code>, message: <text>}`
from the tools, and as exit code 2 with the same text on stderr from the CLI.
No failure ever falls back to an unauthenticated call.

- `invalid_window`: posted range reversed or wider than one year. Raised
  before any API call.
- `invalid_profile`: a filter profile file is missing, unreadable, not
  valid JSON, or carries unknown or mistyped fields. Raised before any
  API call. (Added by the 2026-12-28 amendment.)
- `credential_unavailable`: neither credential route could supply a key
  (connection not registered or key not yet saved, and `SAM_GOV_API_KEY`
  unset). Message names both fixes.
- `credential_rejected`: HTTP 401 or 403 from SAM.gov.
- `rate_limited`: HTTP 429. No retry inside the call. The next scheduled run
  is the retry.
- `upstream_error`: HTTP 5xx or a network failure. One retry after a short
  pause for 5xx only, because GET search is idempotent.
- `bad_response`: the response body was not the expected JSON shape.
- `not_found` (get_opportunity only): no notice with that ID in the window.

### Scan report shape (CLI digest)

Plain text on stdout. A header line with the window and counts, then a `New`
section and an `Updated` section. Each notice prints one block: title,
agency, NAICS, set-aside, response deadline, and the SAM.gov link
(`uiLink`). An empty scan prints the header and `No new or updated notices.`

## Amendments

### Amendment 2026-12-28: public release, filter profiles, standalone transport

Ordered by the owner the same day as slice 1: publish the scanner as a
public open-source repository in the AXIOVEX GitHub org, properly
scaffolded (MIT license, README, CHANGELOG under Keep a Changelog, semver,
AGENTS.md working rules, an agent skill file, contributing and security
docs, GitHub templates, CI workflow). Three behavior changes ride with it:

1. **Filter profiles (generalizes the standing filter set).** Filters are
   configuration: a JSON profile loaded by path (`load_profile` in
   `filters.py`), with the schema documented in `filters.py` and the
   README. The Axiovex set ships unchanged as
   `examples/axiovex-profile.json` (the codes are public on the published
   capability statement). With no profile configured, the code defaults to
   no filters: one unfiltered pull, every set-aside kept, no notice-type
   filter. `scan_new` gains the `profile_path` input and the
   `SAMGOV_SCANNER_PROFILE` environment fallback; the CLI gains
   `--profile`. New error code: `invalid_profile`. Claims: C-9 amended,
   C-12 added.
2. **Standalone credential transport.** The public build supports reading
   the key from the `SAM_GOV_API_KEY` environment variable (standard MCP
   practice), used only when the connector credential exchange cannot
   supply a surrogate. The connector transport (`custom.sam-gov`) remains
   the Axiovex deployment route and the default when available. The
   invariant that survives, and stays tested: the key value never appears
   in code, documentation, logs, command-line arguments, test fixtures, or
   the seen ledger, and only the transport module reads it. Claim C-3
   amended; tests TC-3a to TC-3e.
3. **Packaging.** `pyproject.toml` carries the package metadata at version
   0.1.0 (semver), the `mcp==1.30.0` pin, and an
   `axiovex-opportunity-scanner` console entry point. Releases are tagged
   `vX.Y.Z`; release notes come from the CHANGELOG entry.

The CI workflow ships with the public repo. Hosted GitHub Actions on the
AXIOVEX org is currently billing-blocked, so the workflow has not run on
GitHub at release time; local test runs remain the verified path, recorded
in tasks.md. Nothing in this amendment makes a live SAM.gov call: the live
verification items B1 and B2 in tasks.md stay open until the owner's key
exists.

### Amendment 2026-12-28 (second): live-API parameter fix, agency derivation, client-side guards

The owner's API key was connected on 2026-12-28 and the first live scan
exposed a defect the mocked suite could not see: `client.py` sent the
NAICS and PSC filters as `naicsCode` and `pscCode`, parameter names the
Get Opportunities v2 API silently ignores. The scan therefore pulled
unfiltered results (4,300 records in the 7-day window, versus 19 for
NAICS 541611 alone) and wrote 811 non-matching entries into the local
seen ledger before the defect was caught. That digest was never sent
anywhere, and the polluted ledger was deleted the same day (recorded in
tasks.md). Fixes, all verified against the live API on 2026-12-28:

1. **Parameter names.** The NAICS filter is sent as `ncode` and the PSC
   filter as `ccode`, the documented v2 parameter names. Live proof: a
   30-day pull with `ncode=541611` and `ccode=R405` returned 5 records,
   every one with `classificationCode` R405 and `naicsCode` 541611. The
   normalized notice shape keeps its own field names (`naicsCode`,
   `pscCode`); only the wire parameters change. Claim C-2 amended.
2. **Agency derivation.** Search records carry no `organizationName`;
   the agency hierarchy is the dot-separated `fullParentPathName`
   (for example `DEPT OF DEFENSE.DEPT OF THE NAVY.NAVSUP...`). The
   normalized `agency` is now the first two segments of that path,
   title-cased with small words (of, the, and, for) kept lowercase and
   short all-caps acronyms preserved: `Dept of Defense / Dept of the
   Navy`. When `fullParentPathName` is absent, the normalizer falls back
   to the previous department / sub-tier join. This supersedes the
   "department / sub-tier joined" wording in the normalized notice shape
   above. The normalized shape also gains a `naicsCodes` list (the API's
   own list field, falling back to the single `naicsCode`).
3. **Client-side guards in the scan path (defense in depth).** A server
   that silently ignores a filter must not be able to flood a digest
   again. `run_scan` now drops, before the set-aside gate and the
   ledger, any returned record whose NAICS codes (`naicsCode` or the
   `naicsCodes` list) do not intersect the active profile's NAICS set,
   and any record whose display `type` is outside the profile's notice
   types. The display-type map lives in `filters.py`: `o` Solicitation,
   `k` Combined Synopsis/Solicitation, `r` Sources Sought,
   `p` Presolicitation; matching is case-insensitive. A profile with no
   NAICS codes or no notice types guards on neither. The scan result
   gains a `guardDropped` count. The `ptype` request parameter was and
   remains sent; live proof on 2026-12-28: the 7-day NAICS 541611 pull
   with `ptype=o,k,r,p` returned 11 records, all of allowed types.
   `search_opportunities` stays a pass-through search; the guards apply
   to scans only. Claim C-13 added; claim C-12 wording corrected.

Released as version 0.1.1 (patch: fixes, no interface change).

### Amendment 2026-12-28 (third): Go port; the scanner becomes a three-server suite

Ordered by the owner the same day: all of Axiovex's opportunity
tooling lives in this one repo, in Go — the SAM.gov server plus a new
Michigan server (spec 002) and a new grants-intelligence server (spec
003), packaged as subfolders with shared internal packages. Language
ruling, recorded here and in the root README: **Go**. The workload is
I/O-bound HTTP + JSON + a local ledger; Go gives single static
binaries per server with zero runtime dependencies for users, an
official MCP SDK (github.com/modelcontextprotocol/go-sdk), and a
strong standard-library HTTP stack. Rust + PyO3 bindings would double
the build and packaging surface for no measurable gain at this
workload, and a Python runtime dependency is exactly the install
friction the binaries remove.

What changed:

1. **Implementation language.** The SAM.gov server is ported from
   Python to Go (`cmd/samgov-scanner` + `internal/samgov`), preserving
   the v0.1.1 verified behavior exactly: wire parameters
   `ncode`/`ccode`/`ptype`, agency derivation from
   `fullParentPathName`, the client-side NAICS and notice-type guards
   (C-13), the set-aside gate, the dual credential transport, and the
   error contract. The Python test cases are ported to Go tests with
   the same TC IDs (see claims.md).
2. **Credential exchange in Go.** The connector route no longer
   imports the host's Python helper. The Go transport speaks the
   exchange protocol natively: a POST to authd over its unix socket
   (`/v1/credentials/surrogate`, socket path from `JARVIS_AUTHD_SOCK`
   or `/run/hatch/auth/authd.sock`) returns the `hsurr:` surrogate
   entry for `custom.sam-gov`, whose `query_param` placement the
   transport applies. The `SAM_GOV_API_KEY` environment fallback and
   the C-3 invariant are unchanged.
3. **Error text never carries the URL.** Go's `*url.Error` embeds the
   request URL, which carries the credential parameter. The transport
   unwraps it before formatting any failure, so neither the key nor
   the surrogate can reach a log through an error message. (The first
   live Go call surfaced exactly this, plus a TLS handshake timeout
   from the default 10-second handshake limit; the production client
   now allows 30 seconds for the handshake inside the 60-second
   overall timeout.) Claim C-3 amended; test TC-3f added.
4. **Shared packages.** Filter profiles, the seen ledger, and the
   digest renderer moved to `internal/profile`, `internal/ledger`,
   and `internal/digest`, shared with specs 002 and 003. The profile
   schema grew optional fields the other servers use (`keywords`,
   `commodity_codes`, `agencies`, `eligibilities`,
   `funding_categories`, `funding_instruments`, `opp_statuses`);
   unknown fields are still rejected. The on-disk ledger format is
   unchanged, so a ledger written by the Python build stays valid:
   the first Go scan of 2026-12-28 matched the same 36 notices and
   preserved every `firstSeen`; because the canonical record hash is
   computed over the Go normalized form, those 36 classified once as
   `updated`. Steady state resumes from there.
5. **CLI shape.** The Python `bin/scan.py` is replaced by the
   `samgov-scanner scan` subcommand with the same flags and
   semantics (`--days`, `--from`, `--to`, `--profile`, `--ledger`;
   digest on stdout; exit 2 on error). The default ledger path is
   `data/seen-ledger.jsonl` relative to the working directory (the
   Python build anchored it to the project root); run from the repo
   root, as the scheduled job does, or pass `--ledger`. The MCP
   server is the same binary with no subcommand.
6. **Python removed.** `src/`, `tests/`, `bin/`, `pyproject.toml`,
   and `requirements.txt` leave main at this amendment. The Python
   implementation stays reachable at tags v0.1.0 and v0.1.1; v0.1.1
   is the last Python release.

Released as suite version 0.2.0 (minor: new servers and a language
port, no tool-contract change).

## Governance constraints carried into this build

- Filter claims stay inside the nine registered NAICS and nine registered
  PSCs from the governance record. Nothing in the scanner may imply a
  capability, certification, or code Axiovex has not registered.
- Procurement only. No grants, no assistance listings, ever (Financial
  Assistance Response: No).
- The scanner reads public notices only. It holds no SAM.gov login and takes
  no action in SAM.gov, SIGMA, or anywhere else.
