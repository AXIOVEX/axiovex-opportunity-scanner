# Plan: Spec 002 Michigan Opportunity Scanner

## Route research (2026-12-28)

Question: is there a lawful programmatic public route to State of
Michigan solicitations — an official API, a public feed, or a
published dataset — that a scanner may consume without credentials,
without bypassing access controls or bot checks, and without
automating a web UI?

Routes checked, with what each returned:

1. **SIGMA Vendor Self Service (VSS)** — the state's system of
   record for solicitations (sigma.michigan.gov, path
   `/PRDVSS1X1/Advantage4`). Fetched 2026-12-28: HTTP 200, a CGI
   Advantage "Sofia" single-page application. The page payload is an
   embedded `moInitialResponse` JSON describing a page/action
   protocol (initial page `vss.page.VAXXX03150`); every interaction
   is a stateful action POST inside that proprietary protocol.
   Public solicitation search exists for humans without a login
   ("View Published Solicitations"), but there is no documented API,
   no feed, and no stable public URL scheme for results. Consuming
   it programmatically means reverse-engineering and automating a
   web UI protocol: out of scope under this spec's constraints, and
   fragile by construction.
2. **Michigan Vendor Opportunity Dashboard** (michigan.gov, DTMB
   Contract Connect) — a forecasting list of active and planned
   procurement projects, updated weekly. Fetched 2026-12-28: the
   page embeds a Power BI publish-to-web visualization. Power BI
   public embeds expose no supported data API for third-party
   consumers; the underlying query endpoint is an internal,
   undocumented surface.
3. **michigan.gov bid postings / Bid Proposals pages** — the public
   Bid Proposals page lists awarded bids and public copies of
   submissions, not open solicitations. Not a solicitation source.
4. **MITN / BidNet Direct** — many Michigan local opportunities, and
   some state-adjacent ones, post through BidNet. Solicitation
   detail is gated behind registration (and, for full access,
   subscription), and BidNet's terms restrict automated access. Not
   an open route.
5. **Open data** — Michigan's Socrata presence has no
   data.michigan.gov domain (the Socrata catalog API answers
   "Domain not found"), and no Michigan solicitations dataset was
   found on the state's GIS/open-data portals.
6. **SIGMA solicitation notifications** (from the spec 001 design):
   SIGMA emails matching solicitation notices to the vendor contact
   for the commodity codes on the vendor record. That is a mailbox
   route, not a data route for this server, and confirming the
   commodity-code selections on the live record remains an
   owner-session step in SIGMA. It is unchanged by this spec and
   remains the practical near-term channel.

**Finding:** no lawful programmatic public route exists today. The
build therefore ships the complete server against the `Source`
interface with the shipped source returning `route_unavailable`,
per the owner-approved fallback for exactly this case. Nothing in
the build scrapes, automates, or logs into SIGMA.

## Architecture

Mirrors spec 001's shape, sharing the suite's packages:

- `internal/michigan`: `Record` (normalized shape), `Query`,
  the `Source` interface, `SigmaSource` (returns
  `route_unavailable`), `RunScan` (guards, ledger, result), and
  `RenderDigest`.
- `internal/profile`: the shared profile; Michigan uses `keywords`
  and `commodity_codes`.
- `internal/ledger`: the shared seen ledger, default file
  `data/michigan-ledger.jsonl`.
- `cmd/michigan-scanner`: MCP stdio server (`search_opportunities`,
  `get_opportunity`, `scan_new`) plus the `scan` CLI subcommand,
  both over `RunScan`.

## What a future route must satisfy

A `Source` implementation may be added when a route is (a) public
or licensed for Axiovex's use, (b) documented or published as a data
surface (API, feed, or dataset), and (c) consumable without
credentials from Axiovex's vendor account and without automating a
web UI. The implementation gets its own claims and tests in this
spec before it ships; the tools and contracts above do not change.

## Verification

- Unit tests with a fixture `Source`: scan dedupe and update
  classification, the keyword and commodity-code guards, the digest,
  and the shipped source's `route_unavailable` behavior
  (`internal/michigan/michigan_test.go`).
- MCP smoke test: the server starts and lists its three tools; a
  `search_opportunities` call returns the `route_unavailable` error
  object (not a protocol error).
- Live check: the CLI scan exits 2 with `route_unavailable`. That is
  the designed live behavior until a route exists; it is reported as
  such, never as an empty result.
