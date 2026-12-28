#!/usr/bin/env python3
"""CLI wrapper for the SAM.gov opportunity scan.

Calls the same run_scan code path as the MCP scan_new tool and prints the
plain-language digest to stdout, so a scheduled job can run it without MCP.

Usage:
  scan.py [--days N] [--from YYYY-MM-DD] [--to YYYY-MM-DD]
          [--profile PATH] [--ledger PATH]

Exit codes: 0 scan completed (including an empty scan), 2 scanner error
(the error text goes to stderr). The API key is never an argument: it
comes from the transport (connector exchange, or the SAM_GOV_API_KEY
environment variable). The profile comes from --profile, else the
SAMGOV_SCANNER_PROFILE environment variable, else the default unfiltered
profile.
"""
from __future__ import annotations

import argparse
import os
import sys

sys.path.insert(
    0,
    os.path.join(
        os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "src"
    ),
)

from samgov_scanner import filters, scan, transport  # noqa: E402
from samgov_scanner.errors import ScannerError  # noqa: E402


def main() -> int:
    parser = argparse.ArgumentParser(description="SAM.gov opportunity scan")
    parser.add_argument("--days", type=int, default=7,
                        help="window length in days ending today (default 7)")
    parser.add_argument("--from", dest="posted_from", default=None,
                        help="window start, ISO date")
    parser.add_argument("--to", dest="posted_to", default=None,
                        help="window end, ISO date")
    parser.add_argument("--profile", default=None,
                        help="filter profile JSON path (or set "
                             "SAMGOV_SCANNER_PROFILE)")
    parser.add_argument("--ledger", default=scan.DEFAULT_LEDGER_PATH,
                        help="seen-ledger path")
    args = parser.parse_args()
    try:
        profile_path = args.profile or os.environ.get("SAMGOV_SCANNER_PROFILE")
        profile = (
            filters.load_profile(profile_path)
            if profile_path
            else filters.DEFAULT_PROFILE
        )
        result = scan.run_scan(
            transport.fetch_json,
            posted_from=args.posted_from,
            posted_to=args.posted_to,
            days=args.days,
            ledger_path=args.ledger,
            profile=profile,
        )
    except ScannerError as exc:
        print(f"scan failed [{exc.code}]: {exc.message}", file=sys.stderr)
        return 2
    sys.stdout.write(scan.render_digest(result))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
