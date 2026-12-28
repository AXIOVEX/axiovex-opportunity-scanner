"""SAM.gov Get Opportunities API v2 client.

Pure request building, pagination, and response normalization. The actual
HTTP fetch is injected as a callable with the signature

    fetch(params: dict) -> dict

so tests drive this module with a mock and production passes
transport.fetch_json. This module never sees the API key: the transport
adds it to the request URL (connector credential exchange when available,
otherwise the SAM_GOV_API_KEY environment variable).
"""
from __future__ import annotations

import datetime as _dt
from typing import Callable, Optional, Sequence

from .errors import ScannerError

API_PATH = "/opportunities/v2/search"
MAX_LIMIT = 1000
MAX_WINDOW_DAYS = 366


def parse_iso_date(value: str, field: str) -> _dt.date:
    try:
        return _dt.date.fromisoformat(value)
    except (TypeError, ValueError):
        raise ScannerError(
            "invalid_window", f"{field} must be an ISO date (YYYY-MM-DD), got {value!r}"
        )


def validate_window(posted_from: str, posted_to: str) -> tuple[_dt.date, _dt.date]:
    start = parse_iso_date(posted_from, "posted_from")
    end = parse_iso_date(posted_to, "posted_to")
    if end < start:
        raise ScannerError(
            "invalid_window",
            f"posted_to {posted_to} is before posted_from {posted_from}",
        )
    if (end - start).days > MAX_WINDOW_DAYS:
        raise ScannerError(
            "invalid_window",
            "posted window is wider than one year, which the SAM.gov API rejects",
        )
    return start, end


def api_date(d: _dt.date) -> str:
    """Format a date the way the SAM.gov API requires: MM/DD/YYYY."""
    return d.strftime("%m/%d/%Y")


def clamp_limit(limit: Optional[int]) -> int:
    if limit is None:
        return 100
    return max(1, min(int(limit), MAX_LIMIT))


def build_params(
    posted_from: str,
    posted_to: str,
    *,
    naics_code: Optional[str] = None,
    psc_code: Optional[str] = None,
    set_aside: Optional[str] = None,
    notice_types: Optional[Sequence[str]] = None,
    keyword: Optional[str] = None,
    state: Optional[str] = None,
    limit: Optional[int] = 100,
    offset: int = 0,
) -> dict:
    """Build one API request parameter map. Validates the window first."""
    start, end = validate_window(posted_from, posted_to)
    params: dict = {
        "postedFrom": api_date(start),
        "postedTo": api_date(end),
        "limit": clamp_limit(limit),
        "offset": int(offset),
    }
    # The v2 API's documented filter names are ncode (NAICS) and ccode
    # (PSC/classification). It silently ignores naicsCode / pscCode, which
    # is how the first live scan came back unfiltered (spec 001, second
    # amendment, 2026-12-28).
    if naics_code:
        params["ncode"] = naics_code
    if psc_code:
        params["ccode"] = psc_code
    if set_aside:
        params["typeOfSetAside"] = set_aside
    if notice_types:
        params["ptype"] = ",".join(notice_types)
    if keyword:
        params["title"] = keyword
    if state:
        params["state"] = state
    return params


_SMALL_WORDS = {"of", "the", "and", "for"}


def _title_segment(segment: str) -> str:
    """Title-case one all-caps path segment for display: small words stay
    lowercase (except as the first word) and short all-caps acronyms
    (US, DOD) are preserved."""
    words = []
    for index, word in enumerate(segment.split()):
        if index > 0 and word.lower() in _SMALL_WORDS:
            words.append(word.lower())
        elif word.isalpha() and word.isupper() and len(word) <= 3:
            words.append(word)
        else:
            words.append(word.capitalize())
    return " ".join(words)


def derive_agency(raw: dict) -> str:
    """Agency display name for a record.

    Search records carry no organizationName; the hierarchy is the
    dot-separated fullParentPathName (DEPT OF DEFENSE.DEPT OF THE
    NAVY.NAVSUP...). The agency is its first two segments, title-cased:
    "Dept of Defense / Dept of the Navy". Falls back to the department /
    sub-tier join when the path is absent."""
    path = raw.get("fullParentPathName") or ""
    segments = [part.strip() for part in path.split(".") if part.strip()]
    if segments:
        return " / ".join(_title_segment(part) for part in segments[:2])
    department = raw.get("department") or ""
    sub_tier = raw.get("subTier") or ""
    return " / ".join(part for part in (department, sub_tier) if part)


def normalize_notice(raw: dict) -> dict:
    """Reduce one API record to the spec's normalized notice shape."""
    naics_codes = raw.get("naicsCodes")
    if not isinstance(naics_codes, list) or not naics_codes:
        naics_codes = [raw["naicsCode"]] if raw.get("naicsCode") else []
    return {
        "noticeId": raw.get("noticeId"),
        "title": raw.get("title") or "",
        "solicitationNumber": raw.get("solicitationNumber"),
        "agency": derive_agency(raw),
        "type": raw.get("type"),
        "typeOfSetAside": raw.get("typeOfSetAside") or None,
        "naicsCode": raw.get("naicsCode"),
        "naicsCodes": naics_codes,
        "pscCode": raw.get("classificationCode"),
        "postedDate": raw.get("postedDate"),
        "updatedDate": raw.get("updatedDate"),
        "responseDeadLine": raw.get("responseDeadLine"),
        "state": raw.get("state"),
        "active": raw.get("active"),
        "uiLink": raw.get("uiLink") or "",
    }


def _page(fetch: Callable[[dict], dict], params: dict) -> tuple[list[dict], int]:
    payload = fetch(params)
    if not isinstance(payload, dict) or "opportunitiesData" not in payload:
        raise ScannerError(
            "bad_response", "SAM.gov response did not carry an opportunitiesData list"
        )
    records = payload.get("opportunitiesData") or []
    total = payload.get("totalRecords")
    if total is None:
        total = len(records)
    return records, int(total)


def search(
    fetch: Callable[[dict], dict],
    posted_from: str,
    posted_to: str,
    *,
    naics_codes: Optional[Sequence[str]] = None,
    psc_code: Optional[str] = None,
    set_aside: Optional[str] = None,
    notice_types: Optional[Sequence[str]] = None,
    keyword: Optional[str] = None,
    state: Optional[str] = None,
    limit: Optional[int] = 100,
    offset: int = 0,
) -> dict:
    """One logical search. Several NAICS codes mean one request per code,
    merged and deduped by noticeId. No pagination beyond the caller's page.
    Returns {totalRecords, returned, requestsUsed, notices}."""
    codes = list(naics_codes) if naics_codes else [None]
    merged: dict[str, dict] = {}
    total_records = 0
    requests = 0
    for code in codes:
        params = build_params(
            posted_from,
            posted_to,
            naics_code=code,
            psc_code=psc_code,
            set_aside=set_aside,
            notice_types=notice_types,
            keyword=keyword,
            state=state,
            limit=limit,
            offset=offset,
        )
        records, total = _page(fetch, params)
        requests += 1
        total_records += total
        for raw in records:
            notice = normalize_notice(raw)
            if notice["noticeId"]:
                merged[notice["noticeId"]] = notice
    return {
        "totalRecords": total_records,
        "returned": len(merged),
        "requestsUsed": requests,
        "notices": list(merged.values()),
    }


def search_all_pages(
    fetch: Callable[[dict], dict],
    posted_from: str,
    posted_to: str,
    *,
    naics_code: Optional[str] = None,
    psc_code: Optional[str] = None,
    set_aside: Optional[str] = None,
    notice_types: Optional[Sequence[str]] = None,
    keyword: Optional[str] = None,
    state: Optional[str] = None,
    page_size: int = MAX_LIMIT,
) -> dict:
    """Fetch every page for a single NAICS code (or none). Used by scans,
    where missing a notice is worse than one extra request."""
    collected: dict[str, dict] = {}
    requests = 0
    offset = 0
    page_size = clamp_limit(page_size)
    while True:
        params = build_params(
            posted_from,
            posted_to,
            naics_code=naics_code,
            psc_code=psc_code,
            set_aside=set_aside,
            notice_types=notice_types,
            keyword=keyword,
            state=state,
            limit=page_size,
            offset=offset,
        )
        records, total = _page(fetch, params)
        requests += 1
        for raw in records:
            notice = normalize_notice(raw)
            if notice["noticeId"]:
                collected[notice["noticeId"]] = notice
        offset += len(records)
        if not records or offset >= total:
            break
    return {
        "totalRecords": total,
        "returned": len(collected),
        "requestsUsed": requests,
        "notices": list(collected.values()),
    }


def get_opportunity(fetch: Callable[[dict], dict], notice_id: str) -> dict:
    """Fetch one notice by noticeId over a one-year window ending today."""
    today = _dt.date.today()
    start = today - _dt.timedelta(days=365)
    params = {
        "noticeid": notice_id,
        "postedFrom": api_date(start),
        "postedTo": api_date(today),
        "limit": 1,
        "offset": 0,
    }
    payload = fetch(params)
    records = (payload or {}).get("opportunitiesData") or []
    if not records:
        raise ScannerError("not_found", f"no notice with ID {notice_id} in the last year")
    return normalize_notice(records[0])
