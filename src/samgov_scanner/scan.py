"""run_scan: the shared code path behind the MCP scan_new tool and the CLI.

Pulls a filter profile for a posted window, applies the profile's
client-side NAICS and notice-type guards (C-13) and its set-aside gate,
dedupes against the seen ledger, updates the ledger, and returns only
new and updated notices. With no profile, the default profile applies
no filters.
"""
from __future__ import annotations

import datetime as _dt
import os
from typing import Callable, Optional

from . import client, filters, ledger as ledger_mod

PROJECT_ROOT = os.path.dirname(
    os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
)
DEFAULT_LEDGER_PATH = os.path.join(PROJECT_ROOT, "data", "seen-ledger.jsonl")


def default_window(days: int) -> tuple[str, str]:
    today = _dt.date.today()
    start = today - _dt.timedelta(days=days)
    return start.isoformat(), today.isoformat()


def run_scan(
    fetch: Callable[[dict], dict],
    *,
    posted_from: Optional[str] = None,
    posted_to: Optional[str] = None,
    days: int = 7,
    ledger_path: str = DEFAULT_LEDGER_PATH,
    today: Optional[str] = None,
    profile: Optional[filters.FilterProfile] = None,
) -> dict:
    if profile is None:
        profile = filters.DEFAULT_PROFILE
    if posted_from is None or posted_to is None:
        d_from, d_to = default_window(days)
        posted_from = posted_from or d_from
        posted_to = posted_to or d_to
    # Validate once up front so a bad window fails before any request.
    client.validate_window(posted_from, posted_to)
    today = today or _dt.date.today().isoformat()

    # One wide pull per NAICS code in the profile, or a single unfiltered
    # pull when the profile names no codes.
    codes = list(profile.naics_codes) or [None]
    notice_types = list(profile.notice_types) or None
    fetched: dict[str, dict] = {}
    requests_used = 0
    guard_dropped = 0
    for code in codes:
        result = client.search_all_pages(
            fetch,
            posted_from,
            posted_to,
            naics_code=code,
            notice_types=notice_types,
            page_size=client.MAX_LIMIT,
        )
        requests_used += result["requestsUsed"]
        for notice in result["notices"]:
            # Client-side guards first (C-13): the API silently ignores
            # a filter it does not recognize, so an off-profile record
            # must never reach the set-aside gate or the ledger.
            if not profile.keeps_naics(notice) or not profile.keeps_type(notice):
                guard_dropped += 1
                continue
            if not profile.keeps(notice):
                continue
            fetched[notice["noticeId"]] = notice

    entries = ledger_mod.load_ledger(ledger_path)
    new_notices: list[dict] = []
    updated_notices: list[dict] = []
    for notice in fetched.values():
        state = ledger_mod.classify(entries, notice)
        if state == "new":
            new_notices.append(notice)
        elif state == "updated":
            updated_notices.append(notice)
        if state != "unchanged":
            ledger_mod.apply_notice(entries, notice, today)
    if new_notices or updated_notices:
        ledger_mod.save_ledger(ledger_path, entries)

    def sort_key(n: dict):
        return (n.get("responseDeadLine") or "9999", n.get("title") or "")

    return {
        "profile": profile.name,
        "window": {"postedFrom": posted_from, "postedTo": posted_to},
        "requestsUsed": requests_used,
        "guardDropped": guard_dropped,
        "totalFetched": len(fetched),
        "newCount": len(new_notices),
        "updatedCount": len(updated_notices),
        "new": sorted(new_notices, key=sort_key),
        "updated": sorted(updated_notices, key=sort_key),
    }


def _format_notice(notice: dict) -> str:
    set_aside = notice.get("typeOfSetAside") or "unrestricted"
    deadline = notice.get("responseDeadLine") or "no deadline listed"
    return (
        f"- {notice.get('title') or '(untitled notice)'}\n"
        f"  Agency: {notice.get('agency') or 'not listed'}\n"
        f"  NAICS: {notice.get('naicsCode') or 'not listed'}"
        f"  |  Set-aside: {set_aside}"
        f"  |  Response deadline: {deadline}\n"
        f"  {notice.get('uiLink') or ''}"
    )


def render_digest(result: dict) -> str:
    window = result["window"]
    lines = [
        f"Opportunity scan (profile: {result.get('profile', 'default')})"
        f" | posted {window['postedFrom']} to {window['postedTo']}"
        f" | {result['totalFetched']} notices matched the profile"
        f" | {result['newCount']} new, {result['updatedCount']} updated",
        "",
    ]
    if result["new"]:
        lines.append("New:")
        lines.extend(_format_notice(n) for n in result["new"])
        lines.append("")
    if result["updated"]:
        lines.append("Updated:")
        lines.extend(_format_notice(n) for n in result["updated"])
        lines.append("")
    if not result["new"] and not result["updated"]:
        lines.append("No new or updated notices.")
    return "\n".join(lines).rstrip() + "\n"
