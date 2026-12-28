"""MCP server (stdio) for the SAM.gov opportunity scanner.

Thin wrappers over client.search, client.get_opportunity, and
scan.run_scan with the production transport. Run it with:

    python -m samgov_scanner.server

or through the installed `axiovex-opportunity-scanner` command. Tools
return JSON. Scanner failures return the spec's error object
{error, message} instead of raising, so a calling agent reads the code.

Configuration: set SAMGOV_SCANNER_PROFILE to the path of a filter profile
JSON file to give scan_new a standing profile; without it, scan_new uses
the default (unfiltered) profile unless a call passes profile_path. The
API key comes from the transport (connector exchange, or the
SAM_GOV_API_KEY environment variable); it is never a tool argument.
"""
from __future__ import annotations

import json
import os
from typing import Optional

from mcp.server.fastmcp import FastMCP

from . import client, filters, scan, transport
from .errors import ScannerError

mcp = FastMCP("axiovex-opportunity-scanner")


def _guard(fn) -> str:
    try:
        return json.dumps(fn(), indent=2)
    except ScannerError as exc:
        return json.dumps(exc.to_dict(), indent=2)


def _resolve_profile(profile_path: Optional[str]) -> filters.FilterProfile:
    path = profile_path or os.environ.get("SAMGOV_SCANNER_PROFILE")
    if path:
        return filters.load_profile(path)
    return filters.DEFAULT_PROFILE


@mcp.tool()
def search_opportunities(
    posted_from: str,
    posted_to: str,
    naics_codes: Optional[list[str]] = None,
    psc_code: Optional[str] = None,
    set_aside: Optional[str] = None,
    notice_types: Optional[list[str]] = None,
    keyword: Optional[str] = None,
    state: Optional[str] = None,
    limit: int = 100,
    offset: int = 0,
) -> str:
    """Search SAM.gov contract opportunities. Dates are ISO (YYYY-MM-DD).
    naics_codes takes several codes (one request each, merged). set_aside is
    one SAM.gov typeOfSetAside code (SBA = total small business). notice_types
    takes API ptype codes (o, k, r, p). Procurement notices only."""
    return _guard(
        lambda: client.search(
            transport.fetch_json,
            posted_from,
            posted_to,
            naics_codes=naics_codes,
            psc_code=psc_code,
            set_aside=set_aside,
            notice_types=notice_types,
            keyword=keyword,
            state=state,
            limit=limit,
            offset=offset,
        )
    )


@mcp.tool()
def get_opportunity(notice_id: str) -> str:
    """Fetch one SAM.gov notice by its noticeId."""
    return _guard(lambda: client.get_opportunity(transport.fetch_json, notice_id))


@mcp.tool()
def scan_new(
    posted_from: Optional[str] = None,
    posted_to: Optional[str] = None,
    days: int = 7,
    profile_path: Optional[str] = None,
) -> str:
    """Run a profile scan and return only notices that are new or changed
    since the last scan with the same ledger. With no dates, scans the last
    `days` days. The profile comes from profile_path, else the
    SAMGOV_SCANNER_PROFILE environment variable, else the default
    unfiltered profile. Updates the seen ledger as a side effect."""
    return _guard(
        lambda: scan.run_scan(
            transport.fetch_json,
            posted_from=posted_from,
            posted_to=posted_to,
            days=days,
            profile=_resolve_profile(profile_path),
        )
    )


def main() -> None:
    mcp.run()


if __name__ == "__main__":
    main()
