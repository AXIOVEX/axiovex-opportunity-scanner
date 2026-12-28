---
name: grants-intelligence
description: Use when researching the federal grant landscape relevant to a profile (what agencies fund, what is open or forecasted) via Grants.gov, with new-opportunity-only reporting across runs. Intelligence and research only; never for applying.
---

# Grants Intelligence

This skill covers the `grants-intel` MCP server (Go binary, spec
003 of the Axiovex Opportunity Scanner suite): keyword-driven
search and standing scans over the Grants.gov public search API,
with the suite's seen-ledger pattern.

## The hard rule

**Intelligence only: visibility and research. This server never
submits, starts, or prepares a grant application, and nothing in
it presents Axiovex Systems, LLC as a grant applicant.** Axiovex's
SAM.gov registration carries a Financial Assistance Response of
No. Use this server to answer "what is the funding landscape" —
which agencies fund a topic, what is open or forecasted, on what
cycles — and stop there. If a request turns toward applying,
preparing an application, or positioning Axiovex as an applicant,
decline that step and say why; findings go to a human for every
later step, outside this tool.

## When to use which tool

- `scan_new` — the standing watch. Applies a profile (keywords
  required), dedupes against the ledger, returns only new and
  updated opportunities. Prefer it for "what is new in grants for
  our topics".
- `search_opportunities` — ad hoc keyword questions with optional
  status, eligibility, agency, funding-category, or
  funding-instrument filters. Does not touch the ledger.
- `get_opportunity` — one opportunity's detail by Grants.gov ID.
  Note: the Grants.gov detail backend was unavailable at this
  server's verification (2026-12-28); an `upstream_error` from
  this tool means their backend, not a bad ID. Search results
  already carry title, agency, dates, and status.

## The filter model

A scan profile carries `keywords` (at least one is required — a
keyword-less scan is rejected with `invalid_profile`, by design),
`opp_statuses` (default `posted` and `forecasted`), and optional
`eligibilities`, `agencies`, `funding_categories`, and
`funding_instruments`. The agency and status filters are also
re-checked client-side against each hit, and the dropped count is
reported as `guardDropped`. The profile comes from the tool's
`profile_path` argument, the `GRANTS_INTEL_PROFILE` environment
variable, or the CLI `--profile` flag. An example ships at
`examples/axiovex-grants-profile.json`.

## Ledger semantics

`data/grants-ledger.jsonl`, keyed by Grants.gov ID: new on first
sight, updated when the normalized record hash changes (search hits
carry no updated stamp), `firstSeen` never moves. Grants scans can
match hundreds of opportunities on a first run — that is the
backlog entering the ledger, not a sudden flood; say so when
reporting a first scan.

## Reporting results

Every digest opens with the standing note ("Grants intelligence
only..."). Report opportunities with title, opportunity number,
agency, status, open and close dates, and the Grants.gov link.
Never add a fit judgment, an eligibility opinion, or a next step
toward applying; the human reader decides what the landscape
means.
