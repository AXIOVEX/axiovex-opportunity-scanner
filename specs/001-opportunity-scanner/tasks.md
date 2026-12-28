# Tasks: Spec 001 Opportunity Scanner

## Slice 1: federal leg (built 2026-12-28)

- [x] T1. Spec package: spec.md, plan.md, claims.md (AEE claims with
  falsifiers and test cases), tasks.md.
- [x] T2. `filters.py`: standing filter set transcribed from the SAM.gov
  governance record (9 NAICS, 9 PSCs, SBA plus unrestricted, ptypes o/k/r/p).
- [x] T3. `client.py`: window validation, ISO to MM/DD/YYYY conversion,
  parameter building with limit clamp, pagination, multi-NAICS merge and
  dedupe, response normalization, get-by-ID.
- [x] T4. `transport.py`: credential exchange only
  (`url_with_surrogate_query_param`, `custom.sam-gov`, host `api.sam.gov`),
  redirects disabled, HTTP status mapped to the spec's error codes, one 5xx
  retry, no 429 retry.
- [x] T5. `ledger.py`: JSONL seen ledger, new/updated classification by
  updatedDate then record hash, firstSeen preserved, atomic write-back.
- [x] T6. `scan.py`: `run_scan` shared code path plus `render_digest`.
- [x] T7. `server.py`: FastMCP stdio server with `search_opportunities`,
  `get_opportunity`, `scan_new`.
- [x] T8. `bin/scan.py` CLI and `bin/run-server.sh` launcher.
- [x] T9. Connector: a local custom connector for the SAM.gov key
  (connector.yaml, CONNECTOR.md, and a probe script), kept outside this
  repo in the operator's environment. The scaffold script could not run
  because the connection is not registered yet, so the doc was written
  from the setup template with the registered details filled in.
  Scaffold never replaces an existing doc, so this is safe when
  registration completes.
- [x] T10. Unit tests with mocked HTTP and a mocked credential exchange.

## Test results (2026-12-28)

Command: `python3 -m unittest discover -s tests -v`
Scope: this project's tests only, per the test scoping rule.

Result: 22 tests ran, all passed (0 failures, 0 errors).

Coverage by claim: C-1 TC-1a/1b/1c, C-2 TC-2a/2b/2c, C-3 TC-3a/3b,
C-4 TC-4, C-5 TC-5, C-6 TC-6, C-7 TC-7a/7b, C-8 TC-8a/8b, C-9 TC-9,
C-10 TC-10a/10b/10c, C-11 TC-11 (digest shape and empty digest), plus a
standing-set shape check (9 NAICS, 9 PSCs).

MCP smoke test: server started from the project venv, listed its three
tools over stdio, and answered a `scan_new` call against the unregistered
credential with the designed `credential_unavailable` error object.
(Recorded after the venv check in the build session.)

## Public release pass (2026-12-28, version 0.1.0)

Owner order, same day as slice 1: publish the scanner as a properly
scaffolded public open-source repo in the AXIOVEX GitHub org, with an
agent skills file, MIT licensing, README, spec-kit + AEE, a Keep a
Changelog changelog, and semver.

- [x] T11. Filter profiles: `filters.py` rewritten around a JSON-loaded
  `FilterProfile` (documented schema); the Axiovex set ships as
  `examples/axiovex-profile.json`; no profile means no filters.
  `scan.py`, `server.py` (`profile_path`, `SAMGOV_SCANNER_PROFILE`), and
  `bin/scan.py` (`--profile`) updated. New error code `invalid_profile`.
- [x] T12. Transport amendment: standalone `SAM_GOV_API_KEY` environment
  route added as the fallback when the connector exchange cannot supply
  a surrogate; the connector route stays the default when available.
  Recorded as an amendment in spec.md; claim C-3 reworded and its source
  scan test updated to enforce the surviving invariant (the key value is
  read only in the transport and never appears in code, docs, logs,
  arguments, fixtures, or the ledger). Claim C-9 amended to the profile
  gates; claim C-12 added for profiles.
- [x] T13. Packaging: `pyproject.toml` (name, description, MIT license,
  Python >=3.11, `mcp==1.30.0`, console entry point), version 0.1.0 in
  pyproject and `__init__.__version__`. Verified: a scratch venv
  `pip install .` succeeds and imports version 0.1.0.
- [x] T14. Scaffolding: MIT LICENSE (Axiovex Systems, LLC, 2026),
  rewritten public README, CHANGELOG.md (Keep a Changelog, Unreleased
  section, 0.1.0 entry dated 2026-12-28), AGENTS.md (spec flow, test
  scoping, changelog and semver discipline, credential hard rule),
  `skills/samgov-opportunity-scanner/SKILL.md`, CONTRIBUTING.md,
  SECURITY.md (reports to security@axiovexsystems.com), expanded
  .gitignore, GitHub issue and PR templates, and
  `.github/workflows/ci.yml` running the unit tests on Python 3.11/3.12.
  CI honesty note: hosted GitHub Actions on the AXIOVEX org is currently
  billing-blocked, so the workflow is shipped for the public repo but has
  not run on GitHub; local runs below are the verified path. CI is NOT
  claimed green.
- [x] T15. Pre-push safety scan: full git history (`git log -p`) and the
  working tree scanned for credential patterns (API key parameters, key
  prefixes, private keys, tokens, .env files). No credentials found. The
  only matches were a local file path containing "sam-registration" (a
  filename, not a key) and the mocked test sentinel surrogate URL
  (`hsurr:SENTINEL`, a placeholder in the mocked-exchange tests). The
  refactor also removed the internal governance-record path from the
  source.
- [x] T16. Tests after the refactor: `python3 -m unittest discover -s
  tests` — 28 tests ran, all passed. MCP smoke test repeated from the
  project venv: the server lists `search_opportunities`,
  `get_opportunity`, and `scan_new`. The suite was also run in a
  simulated standalone checkout (no connector exchange module present):
  28 tests, all passed, so the public CI path does not depend on the
  hosted deployment's credential exchange.
- [x] T17. Publish: public repo AXIOVEX/axiovex-opportunity-scanner
  created, main pushed, tag v0.1.0, GitHub release v0.1.0 from the
  CHANGELOG entry.

## Live fix pass (2026-12-28, version 0.1.1)

The owner's API key was connected on 2026-12-28 and the first live scan
exposed the parameter defect recorded in the spec's second amendment:
the client sent `naicsCode` / `pscCode`, which the API silently ignores,
so the scan pulled the unfiltered board.

- [x] T18. Live verifications (2 API calls, before the fix, using raw
  documented parameters): (a) `ccode` — 30-day window, `ncode=541611`,
  `ccode=R405`: 5 records returned, every one `classificationCode` R405
  and `naicsCode` 541611, so `ccode` filters as documented. (b) `ptype`
  — 7-day window, `ncode=541611`, `ptype=o,k,r,p`: 11 of the window's 19
  NAICS records returned, types only Solicitation, Combined
  Synopsis/Solicitation, and Sources Sought, all inside the allowed set.
  A sample record confirmed `fullParentPathName` (dot-separated,
  all-caps) and the `naicsCodes` list field.
- [x] T19. Code fix: `client.build_params` sends `ncode` / `ccode`;
  `client.normalize_notice` derives `agency` from `fullParentPathName`
  (first two segments, title-cased, department / sub-tier fallback) and
  carries `naicsCodes`; `filters.FilterProfile` gains `keeps_naics` and
  `keeps_type` guards plus the `NOTICE_TYPE_DISPLAY` map; `scan.run_scan`
  applies both guards before the set-aside gate and the ledger and
  reports `guardDropped`. Spec amended (second amendment), claim C-2
  amended, claim C-12 wording corrected, claim C-13 added.
- [x] T20. Regression tests: TC-2a now expects `ncode` / `ccode`; the
  mock fetch helpers key on `ncode`; TC-12d asserts no `ncode` on a
  default scan; new TC-13a (mixed-NAICS pull guarded, `naicsCodes` list
  route, off-profile record absent from the ledger), TC-13b
  (off-profile display types dropped, case-insensitive match), TC-13c
  (agency derivation and fallback). Full suite:
  `python3 -m unittest discover -s tests` — 32 tests ran, all passed
  (28 before this pass, 4 added).
- [x] T21. Ledger reset: `data/seen-ledger.jsonl` deleted. It held 811
  entries written by the unfiltered first live scan (gitignored local
  state). Nothing was ever reported from that ledger: the digest it fed
  was never sent anywhere. The next scan rebuilds the ledger from
  profile-matching records only.
- [x] T22. Release 0.1.1: version bumped in `pyproject.toml` and
  `__init__.__version__`, CHANGELOG 0.1.1 entry (Fixed) dated
  2026-12-28, committed and pushed to AXIOVEX/axiovex-opportunity-scanner,
  tag `v0.1.1`, GitHub release created from the CHANGELOG entry.
- [x] T23. Post-release live scan with the Axiovex profile (7 days):
  recorded below under Live scan results.

## Live scan results

- 2026-12-28, after the 0.1.1 release: `python3 bin/scan.py --days 7
  --profile examples/axiovex-profile.json` (9 API requests, one per
  profile NAICS code). Result: 36 notices matched the profile, 36 new,
  0 updated; the rebuilt ledger holds exactly those 36. Spot-check:
  all 36 digest NAICS codes are in the profile (the distinct set is
  exactly the profile's nine codes), the first five checked individually
  (541512, 541715, 541512, 541612, 518210) all match, and every digest
  set-aside is SBA or unrestricted. Agencies render from
  `fullParentPathName` (for example "Dept of Defense / Dept of the
  Navy"). Known cosmetic quirk: when the first two path segments are
  the same organization (NASA, VA), the agency line repeats it.

## Go port pass (2026-12-28, suite version 0.2.0)

Owner order, same day: one Go monorepo for all three opportunity
servers (SAM.gov, Michigan spec 002, grants-intelligence spec 003),
subfolder packaging, Python removed from main.

- [x] T24. Go port of the SAM.gov server: `internal/samgov` (client,
  transport, scan) and `cmd/samgov-scanner` (MCP server + `scan` CLI
  subcommand), preserving the v0.1.1 behavior contract. Shared
  `internal/profile`, `internal/ledger` (same on-disk format),
  `internal/digest`, `internal/mcpx`, `internal/version`.
- [x] T25. Credential exchange implemented natively in Go (authd unix
  socket, `/v1/credentials/surrogate`, `custom.sam-gov`); the
  `SAM_GOV_API_KEY` fallback and the C-3 invariant are unchanged and
  still test-enforced (TC-3b now scans the Go sources).
- [x] T26. Tests ported with the same TC IDs, plus TC-3f (error text
  never carries the request URL — the first live Go call surfaced
  Go's `*url.Error` embedding the credentialed URL in its text, and
  a TLS handshake timeout from the default 10s handshake limit; the
  transport unwraps URL errors and the production client allows a
  30s handshake inside the 60s overall timeout). Full suite:
  `go test ./...` — 45 tests, all passed. `go vet ./...` clean,
  `gofmt` clean.
- [x] T27. Live verification, 2026-12-28: MCP smoke test lists
  `search_opportunities`, `get_opportunity`, `scan_new`; live scan
  `dist/samgov-scanner scan --days 7 --profile
  examples/axiovex-profile.json` matched 36 notices — the same count
  as the Python 0.1.1 scan — with 0 new and 36 updated (the one-time
  canonical-hash change noted in the spec amendment; every
  `firstSeen` preserved, ledger still 36 lines).
- [x] T28. Python removed from main (`src/`, `tests/`, `bin/`,
  `pyproject.toml`, `requirements.txt`); v0.1.1 stands as the last
  Python release at its tag. Suite released as v0.2.0.

## Blocked on the API key

- [ ] B1. Live verification: once the owner saves the SAM.gov API key
  through the secure flow, run the connector probe, then one
  `search_opportunities` call for NAICS 541611 over 7 days, and check the
  results against the same search by hand on sam.gov. Until then every
  live call is UNTESTED by design.
  Progress 2026-12-28: the key is connected; the probe and live NAICS
  541611 calls ran, and the post-fix profile scan ran clean (see the
  live fix pass above). Still open: the by-hand comparison of results
  against the same search on sam.gov.
- [ ] B2. Registration completion: when `custom.sam-gov` is registered,
  confirm the scaffold state matches the hand-written connector doc
  (placement `query_param:api_key`, host `api.sam.gov`).

## Later slices (not started)

- [ ] L1. Weekday scan cron delivering the CLI digest to the Axiovex
  Systems chat, after B1 passes.
- [ ] L2. State leg design into build: SIGMA solicitation notifications on
  the vendor record (needs the commodity-code selections confirmed in an
  owner SIGMA session), then a public bid-board check as its own slice
  with its own claims. No scraping before that spec exists.
- [ ] L3. Key rotation reminder at day 75 of each 90-day key life.
