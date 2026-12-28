# Axiovex Opportunity Scanner Suite

Three MCP servers and CLIs that watch public opportunity sources for
Axiovex Systems, LLC, each reporting every matching notice exactly
once, plus once more when it changes:

| Server | Source | Spec | What it watches |
| --- | --- | --- | --- |
| `samgov-scanner` | SAM.gov Get Opportunities API v2 | [spec 001](specs/001-opportunity-scanner/) | Federal contract opportunities (procurement) |
| `michigan-scanner` | Michigan state solicitations (SIGMA VSS) | [spec 002](specs/002-michigan-scanner/) | State of Michigan contract opportunities |
| `grants-intel` | Grants.gov public search API | [spec 003](specs/003-grants-intelligence/) | Federal grant opportunities, intelligence only |

All three share one design: a JSON filter profile drives a scan, a
local seen ledger (`data/*.jsonl`) records what has been reported,
and a scan returns only what is new or changed. Each binary is both
an MCP server (stdio, no arguments) and a scan CLI (the `scan`
subcommand), over the same code path.

Two of the three servers are live today. The Michigan server is
complete but its source reports `route_unavailable`: Michigan
publishes solicitations only inside SIGMA VSS, which has no public
API or feed, and this project does not scrape or automate web UIs.
The full route research is in spec 002's plan.

## Why Go

The suite was rewritten from Python to Go at v0.2.0 (the Python
implementation remains at tags v0.1.0 and v0.1.1). The workload is
I/O-bound HTTP + JSON + a local ledger. Go gives:

- **Single static binaries** per server with zero runtime
  dependencies — nothing to install, pin, or keep current for users.
- **An official MCP SDK** (github.com/modelcontextprotocol/go-sdk).
- **A strong standard-library HTTP stack**, which is all this
  workload needs.

Rust with Python bindings would have doubled the build and
packaging surface for no measurable gain at this workload, and a
Python runtime dependency is exactly the install friction the
binaries remove.

## Build

Requires Go 1.25 or newer.

```bash
git clone https://github.com/AXIOVEX/axiovex-opportunity-scanner.git
cd axiovex-opportunity-scanner
go build -o dist/samgov-scanner ./cmd/samgov-scanner
go build -o dist/michigan-scanner ./cmd/michigan-scanner
go build -o dist/grants-intel ./cmd/grants-intel
```

Run the tests (mocked HTTP, no network, no key needed):

```bash
go test ./...
```

## samgov-scanner — SAM.gov contract opportunities

Wraps the SAM.gov Get Opportunities API v2 so an AI assistant (or a
scheduled job) can run a standing watch: pull new notices for a set
of NAICS codes, keep the set-asides and notice types you care
about, and diff the result against the seen ledger.

**Procurement notices only.** This server does not search grants or
financial assistance listings, does not score or rank bids, and
takes no action in SAM.gov. It reads public notices and reports
them. (Grant visibility lives in the separate `grants-intel`
server, under its own intelligence-only rule.)

Tools: `search_opportunities` (window search; filters include NAICS
codes — one request per code, merged and deduped — PSC code,
set-aside, notice types, keyword, state), `get_opportunity` (one
notice by `noticeId`), `scan_new` (profile scan returning only new
and changed notices; updates the ledger). Dates are ISO
(`YYYY-MM-DD`) in and out; the server converts to the API's
`MM/DD/YYYY` and rejects reversed or over-one-year windows before
any request.

### Credential

SAM.gov API keys are free. Sign in at SAM.gov, open Account Details,
and request a Public API Key. An account with a role at a registered
entity gets 1,000 requests per day; a basic account gets 10. Keys
rotate every 90 days.

The server reads the key two ways, in this order:

1. **Connector credential exchange.** In the Muse deployment used
   by Axiovex, the key lives in a registered connection and reaches
   the request as a surrogate through the host's credential
   exchange; the server never sees that key.
2. **`SAM_GOV_API_KEY` environment variable.** The standard
   standalone MCP route.

The key is never a tool argument, never written to a file by this
project, and never appears in logs, output, error text, or the seen
ledger. If no key is available, calls fail closed with a
`credential_unavailable` error. Nothing falls back to an
unauthenticated request.

### CLI

```bash
dist/samgov-scanner scan --days 7 --profile examples/axiovex-profile.json
```

Exit 0 means the scan completed (an empty scan is a success). Exit
2 means a scanner error; the error code and message go to stderr.
The default ledger is `data/seen-ledger.jsonl` relative to the
working directory; run from the repo root or pass `--ledger`.

Example MCP client configuration:

```json
{
  "mcpServers": {
    "samgov-opportunities": {
      "command": "/path/to/dist/samgov-scanner",
      "env": {
        "SAM_GOV_API_KEY": "your key here",
        "SAMGOV_SCANNER_PROFILE": "/path/to/my-profile.json"
      }
    }
  }
}
```

## michigan-scanner — Michigan state opportunities

The Michigan counterpart: same profile, ledger, and digest pattern,
for State of Michigan solicitations. Tools:
`search_opportunities` (keywords / commodity codes),
`get_opportunity`, `scan_new`. Ledger:
`data/michigan-ledger.jsonl`.

**Current state, stated plainly:** there is no lawful programmatic
public route to Michigan solicitations today. SIGMA VSS — the
state's system of record — offers no public API or feed; its public
search is a stateful proprietary web UI; the michigan.gov Vendor
Opportunity Dashboard is a Power BI embed with no supported data
API; MITN/BidNet gates detail behind registration. This server
therefore ships complete against a documented `Source` interface,
and its shipped source returns a `route_unavailable` error carrying
that finding (exit 2 from the CLI). When a lawful route exists — an
official feed, a published dataset, a licensed API — it lands as a
new `Source` implementation with no change to the tools, the
profile, or the ledger. Spec 002 records the research and the
interface.

The example profile (`examples/axiovex-michigan-profile.json`) is
**provisional**: keyword-based, mapped from Axiovex's SAM service
lines, because Axiovex's registered SIGMA commodity-code
selections are not in any written record. It is marked provisional
in its name and will be replaced with the registered codes once
they are confirmed on the live SIGMA vendor record (Axiovex's
Vendor Code is VS0394396).

```bash
dist/michigan-scanner scan --profile examples/axiovex-michigan-profile.json
# exits 2 today: route_unavailable (see spec 002)
```

## grants-intel — federal grant intelligence

**Intelligence only: visibility and research. This server never
submits, starts, or prepares a grant application, and nothing in it
presents Axiovex Systems, LLC as a grant applicant.** Axiovex's
SAM.gov registration carries a Financial Assistance Response of No;
this server exists so a human can see the federal funding landscape
around Axiovex's research and workforce programs, nothing more.

It searches the Grants.gov public search API — the same public,
unauthenticated endpoint the Grants.gov website's own search uses —
so it holds no credential of any kind. Tools:
`search_opportunities` (keyword search with status, eligibility,
agency, funding-category, and funding-instrument filters),
`get_opportunity` (one opportunity's detail), `scan_new` (profile
scan; a profile must name at least one keyword). Ledger:
`data/grants-ledger.jsonl`. Every scan digest opens with the
intelligence-only note above.

```bash
dist/grants-intel scan --profile examples/axiovex-grants-profile.json
```

## Filter profiles

Scans are driven by JSON profiles. Supply one with the
`profile_path` argument of `scan_new`, the `--profile` flag of a
CLI, or the server's environment variable (`SAMGOV_SCANNER_PROFILE`,
`MICHIGAN_SCANNER_PROFILE`, `GRANTS_INTEL_PROFILE`). Fields (all
optional unless a server says otherwise):

| Field | Used by | Meaning |
| --- | --- | --- |
| `name` | all | Free-text label, shown in the digest header. |
| `keywords` | grants, michigan | Search keywords. Required for a grants scan. |
| `naics_codes` | samgov | NAICS codes; a scan makes one wide pull per code. |
| `psc_codes` | samgov | PSC codes of interest, carried for search and reporting. |
| `commodity_codes` | michigan | State commodity codes (NIGP) for guard filtering. |
| `kept_set_asides` | samgov | Set-aside codes to keep; JSON `null` means unrestricted. Omit to keep all. |
| `notice_types` | samgov | API notice type codes: `o` solicitation, `k` combined synopsis/solicitation, `r` sources sought, `p` presolicitation. |
| `agencies` | grants, michigan | Agency codes/names to keep (client-side guard for grants). |
| `eligibilities` | grants | Grants.gov eligibility codes, sent to the API. |
| `funding_categories` | grants | Grants.gov funding category codes, sent to the API. |
| `funding_instruments` | grants | Grants.gov funding instrument codes, sent to the API. |
| `opp_statuses` | grants | Opportunity statuses; default `posted` + `forecasted`. |

Unknown fields are rejected, so a mistyped profile fails loudly
instead of scanning unfiltered. Example profiles ship in
`examples/`: the Axiovex SAM.gov profile (its registered NAICS and
PSC codes, public on its published capability statement), the
provisional Michigan profile, and the grants-intelligence profile.

## The scan and the seen ledger

All three servers share the pattern:

1. Pull matching records from the source (for SAM.gov: one wide
   pull per NAICS code, `limit=1000`, paging while the API reports
   more; a nine-code profile costs about nine requests, far inside
   the 1,000/day entity-role budget).
2. Drop records the profile's guards reject (for SAM.gov: the
   set-aside gate plus the client-side NAICS and notice-type guards
   — the API silently ignores unknown filter parameters, so the
   scan re-checks what each record itself carries).
3. Compare each record with the seen ledger (one JSON object per
   line, keyed by ID). **New** when the ID is absent; **updated**
   when the upstream updated stamp advanced or the normalized
   record's hash changed. `firstSeen` is recorded once and never
   moves.
4. Return only the new and updated records; write the ledger back
   atomically.

## Errors

Tools return errors as JSON objects `{"error": <code>, "message":
<text>}` rather than raising. Codes include `invalid_window`,
`invalid_profile`, `invalid_request`, `credential_unavailable`,
`credential_rejected`, `rate_limited` (HTTP 429, never retried
inside a call), `upstream_error`, `bad_response`, `not_found`, and
`route_unavailable` (Michigan, until a lawful route exists).

## Development

The specifications of record live in `specs/` — spec 001 (SAM.gov),
spec 002 (Michigan), spec 003 (grants intelligence) — each in
spec-kit shape: spec, plan, tasks, and AEE claims with falsifiers
and test cases. Read `AGENTS.md` before changing anything: it
carries the working rules for this repo, including test scoping,
changelog discipline, semantic versioning, and the credential hard
rule. Agent skill files for each server live in `skills/`.

## License

MIT. See `LICENSE`. Copyright 2026 Axiovex Systems, LLC.
