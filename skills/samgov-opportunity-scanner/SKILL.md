---
name: samgov-opportunity-scanner
description: Use when scanning SAM.gov for federal contract opportunities matching a standing filter profile, checking whether a specific SAM.gov notice exists or changed, or running a recurring opportunity watch with new-notice-only reporting.
---

# SAM.gov Opportunity Scanner

This skill covers the `samgov-scanner` MCP server (Go binary, spec 001 of
the Axiovex Opportunity Scanner suite): three tools over the SAM.gov Get
Opportunities API v2, plus a seen ledger that makes repeated scans report
only what is new or changed. The binary with no arguments is the MCP stdio
server; the `scan` subcommand is the CLI for scheduled runs, for example:

```bash
dist/samgov-scanner scan --days 4 --profile examples/axiovex-profile.json
```

(digest on stdout, exit 2 on error — the shape a cron job consumes).

## When to use which tool

- `scan_new` — the standing watch. Use it for "what is new for us" and for
  any scheduled scan. It applies a filter profile, dedupes against the seen
  ledger, updates the ledger, and returns only new and updated notices.
  Prefer it over ad hoc searches whenever the question is about new
  opportunities, because a search alone re-reports old notices.
- `search_opportunities` — ad hoc questions: a keyword, a state, a NAICS
  code outside the profile, a specific window. It does not touch the
  ledger, so its results include notices a scan already reported.
- `get_opportunity` — one notice by `noticeId`, when a scan or search
  result needs a second look or a link needs verifying.

## The filter model

A scan is driven by a profile (JSON): `naics_codes` (one wide pull per
code), `psc_codes` (codes of interest), `kept_set_asides` (set-aside codes
to keep; a JSON `null` entry means unrestricted notices; omit to keep all),
and `notice_types` (`o` solicitation, `k` combined synopsis, `r` sources
sought, `p` presolicitation). With no profile, a scan is unfiltered. The
profile comes from the tool's `profile_path` argument, the
`SAMGOV_SCANNER_PROFILE` environment variable, or the CLI `--profile`
flag. An example profile ships in the repo at
`examples/axiovex-profile.json`.

Set-aside codes are SAM.gov `typeOfSetAside` values; `SBA` is a total small
business set-aside. The gate is applied client-side after the pull, so a
profile that keeps only `SBA` and unrestricted still spends the same
requests as an unfiltered pull over its NAICS codes.

## Rate discipline

- An API key tied to an account with a role at a registered entity allows
  1,000 requests per day; a basic key allows 10. Stay far inside it.
- One scan costs about one request per NAICS code in the profile
  (`limit=1000` per pull) plus a page request for every 1,000 notices in a
  code. A nine-code profile is about nine requests. Never loop
  `search_opportunities` per notice when a scan would do.
- `search_opportunities` with several NAICS codes spends one request per
  code. Keep ad hoc searches narrow: one or two codes, a tight window.
- HTTP 429 returns `rate_limited` and is never retried inside a call. Stop,
  report it, and let the next run be the retry.

## Ledger semantics

- The ledger (`data/seen-ledger.jsonl`) is keyed by `noticeId`. A notice is
  **new** when its ID is absent, **updated** when its `updatedDate`
  advanced or its normalized record hash changed, and otherwise silent.
- `firstSeen` is the local date a notice first entered the ledger and never
  moves. An updated notice keeps its original `firstSeen`.
- Scans with different ledgers do not share memory. If a scan reports
  everything as new, the likely cause is a fresh or different ledger file,
  not a flood of new notices. Say that instead of presenting the full list
  as news.
- The ledger is local state, not source: it is gitignored and never
  committed.

## Reporting results

Report a scan as the digest does: title, agency, NAICS, set-aside, response
deadline, and the SAM.gov link for each new or updated notice. An empty
scan is a result, not a failure: report the window, the profile name, and
that nothing new matched. Never invent a deadline, an agency, or a
set-aside the notice does not carry; missing fields are "not listed".

## Boundaries

- Procurement only. The scanner never searches grants or financial
  assistance, and it takes no action in SAM.gov: no bids, no submissions,
  no account changes. Findings go to a human for every later step.
- The API key is never a tool argument and never appears in output. A
  `credential_unavailable` error means the key is not configured (connector
  connection incomplete, or `SAM_GOV_API_KEY` unset); report it as a setup
  gap, not as an empty result.
