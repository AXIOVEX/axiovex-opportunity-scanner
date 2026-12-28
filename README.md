# Axiovex Opportunity Scanner

An MCP server and CLI that scan SAM.gov for federal contract opportunities
matching a configurable filter profile, and report each matching notice
exactly once, plus once more when the notice changes.

SAM.gov is the U.S. federal government's system for contract opportunities.
This tool wraps its public Get Opportunities API v2 so an AI assistant (or a
scheduled job) can run a standing watch: pull new notices for a set of NAICS
codes, keep the set-asides and notice types you care about, and diff the
result against a local seen ledger so yesterday's notices are not reported
again today.

Procurement notices only. The scanner does not search grants or financial
assistance listings, does not score or rank bids, and takes no action in
SAM.gov. It reads public notices and reports them.

## Tools

The MCP server (stdio) exposes three tools:

| Tool | What it does |
| --- | --- |
| `search_opportunities` | Search notices over a posted-date window. Filters: NAICS codes (one request per code, merged and deduped), PSC code, set-aside code, notice types, keyword, state, limit and offset. |
| `get_opportunity` | Fetch one notice by its SAM.gov `noticeId`. |
| `scan_new` | Run a profile scan and return only notices that are new or changed since the last scan recorded in the seen ledger. Updates the ledger as a side effect. |

Dates are ISO (`YYYY-MM-DD`) in and out of the tools; the server converts to
the API's `MM/DD/YYYY` format and rejects reversed or over-one-year windows
before any request is made.

## Install

Requires Python 3.11 or newer.

```bash
git clone https://github.com/AXIOVEX/axiovex-opportunity-scanner.git
cd axiovex-opportunity-scanner
python3 -m venv .venv
.venv/bin/pip install .
```

Or with uv:

```bash
uv pip install git+https://github.com/AXIOVEX/axiovex-opportunity-scanner
```

Run the MCP server:

```bash
axiovex-opportunity-scanner
# or, from a source checkout without installing:
PYTHONPATH=src python3 -m samgov_scanner.server
```

Example MCP client configuration:

```json
{
  "mcpServers": {
    "samgov-opportunities": {
      "command": "axiovex-opportunity-scanner",
      "env": {
        "SAM_GOV_API_KEY": "your key here",
        "SAMGOV_SCANNER_PROFILE": "/path/to/my-profile.json"
      }
    }
  }
}
```

## Credential

SAM.gov API keys are free. Sign in at SAM.gov, open Account Details, and
request a Public API Key. An account with a role at a registered entity gets
1,000 requests per day; a basic account gets 10. Keys rotate every 90 days.

The server reads the key two ways, in this order:

1. **Connector credential exchange.** In the Muse deployment used by
   Axiovex, the key lives in a registered connection and reaches the
   request as a surrogate through the host's credential exchange. The
   server never sees that key. This is the default when the exchange is
   available.
2. **`SAM_GOV_API_KEY` environment variable.** The standard standalone MCP
   route: set the variable in your MCP client configuration as shown
   above.

The key is never a tool argument, never written to a file by this project,
and never appears in logs, output, or the seen ledger. If no key is
available, calls fail closed with a `credential_unavailable` error. Nothing
falls back to an unauthenticated request.

## Filter profiles

A scan is driven by a JSON profile. With no profile configured, a scan
applies no filters: one unfiltered pull, every notice kept. Supply your own
profile with the `profile_path` argument of `scan_new`, the `--profile`
flag of the CLI, or the `SAMGOV_SCANNER_PROFILE` environment variable.

Profile schema (all fields optional):

| Field | Meaning |
| --- | --- |
| `name` | Free-text label, shown in the scan digest header. |
| `naics_codes` | List of NAICS codes. A scan makes one wide pull per code. Empty means one pull with no NAICS filter. |
| `psc_codes` | List of PSC codes of interest, carried for search and reporting. A scan keys on NAICS; callers filter on `pscCode` client-side. |
| `kept_set_asides` | List of SAM.gov set-aside codes to keep. The JSON `null` entry means unrestricted notices (no set-aside on the notice). Omit the field to keep every set-aside. |
| `notice_types` | List of API notice type codes: `o` solicitation, `k` combined synopsis/solicitation, `r` sources sought, `p` presolicitation. Empty means no type filter. |

An example profile ships at `examples/axiovex-profile.json`: the registered
NAICS and PSC codes of Axiovex Systems, LLC (public on its published
capability statement), keeping total small business set-asides (`SBA`) and
unrestricted notices across the four notice types above.

## The scan and the seen ledger

`scan_new` and the CLI share one code path:

1. For each NAICS code in the profile, one wide pull (`limit=1000`) over the
   posted window, paging while the API reports more records. A nine-code
   profile costs about nine requests per scan, far inside the 1,000/day
   entity-role budget.
2. Notices the profile's set-aside gate drops are discarded.
3. Each remaining notice is compared with the seen ledger
   (`data/seen-ledger.jsonl`, one JSON object per line, keyed by
   `noticeId`). A notice is **new** when its ID is absent. It is **updated**
   when its `updatedDate` advanced, or the hash of its normalized record
   changed. `firstSeen` is recorded once and never moves.
4. The scan returns only the new and updated notices, and the ledger is
   written back atomically.

## CLI

The CLI runs the same scan without MCP and prints a plain-language digest
(title, agency, NAICS, set-aside, response deadline, SAM.gov link per
notice), which suits a scheduled job:

```bash
PYTHONPATH=src python3 bin/scan.py --days 7 --profile examples/axiovex-profile.json
```

Exit code 0 means the scan completed (an empty scan is a success). Exit code
2 means a scanner error; the error code and message go to stderr.

## Errors

Tools return errors as JSON objects `{"error": <code>, "message": <text>}`
rather than raising. Codes: `invalid_window`, `invalid_profile`,
`credential_unavailable`, `credential_rejected`, `rate_limited` (HTTP 429,
never retried inside a call), `upstream_error`, `bad_response`, `not_found`.

## Development

The specification of record is `specs/001-opportunity-scanner/` (spec-kit:
spec, plan, tasks, and AEE claims, each claim carrying a falsifier and test
cases). Read `AGENTS.md` before changing anything: it carries the working
rules for this repo, including test scoping, changelog discipline, and
semantic versioning.

Run the tests (mocked HTTP, no network, no key needed):

```bash
python3 -m unittest discover -s tests -v
```

## License

MIT. See `LICENSE`. Copyright 2026 Axiovex Systems, LLC.
