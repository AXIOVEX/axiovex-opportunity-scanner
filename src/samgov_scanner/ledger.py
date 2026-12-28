"""Seen ledger: one JSON object per line, keyed by noticeId.

A notice is new when its noticeId is absent. It is updated when its
updatedDate advanced past the ledger's lastUpdated, or when the SHA-256
hash of its normalized record differs from the ledger's recordHash.
firstSeen is set once and never moves.
"""
from __future__ import annotations

import hashlib
import json
import os
import tempfile
from typing import Optional


def record_hash(notice: dict) -> str:
    canonical = json.dumps(notice, sort_keys=True, separators=(",", ":"))
    return hashlib.sha256(canonical.encode("utf-8")).hexdigest()


def notice_last_updated(notice: dict) -> Optional[str]:
    return notice.get("updatedDate") or notice.get("postedDate")


def load_ledger(path: str) -> dict[str, dict]:
    entries: dict[str, dict] = {}
    if not os.path.exists(path):
        return entries
    with open(path, "r", encoding="utf-8") as fh:
        for line in fh:
            line = line.strip()
            if not line:
                continue
            entry = json.loads(line)
            entries[entry["noticeId"]] = entry
    return entries


def classify(entries: dict[str, dict], notice: dict) -> str:
    """Return 'new', 'updated', or 'unchanged' for one notice."""
    entry = entries.get(notice["noticeId"])
    if entry is None:
        return "new"
    incoming_updated = notice_last_updated(notice)
    stored_updated = entry.get("lastUpdated")
    if incoming_updated and stored_updated and incoming_updated > stored_updated:
        return "updated"
    if record_hash(notice) != entry.get("recordHash"):
        return "updated"
    return "unchanged"


def apply_notice(entries: dict[str, dict], notice: dict, today: str) -> None:
    """Insert or refresh the ledger entry for a notice, in place."""
    notice_id = notice["noticeId"]
    existing = entries.get(notice_id)
    entries[notice_id] = {
        "noticeId": notice_id,
        "firstSeen": existing["firstSeen"] if existing else today,
        "lastUpdated": notice_last_updated(notice),
        "recordHash": record_hash(notice),
        "title": notice.get("title", ""),
        "responseDeadLine": notice.get("responseDeadLine"),
    }


def save_ledger(path: str, entries: dict[str, dict]) -> None:
    """Write the ledger atomically: temp file in the same folder, rename."""
    folder = os.path.dirname(os.path.abspath(path))
    os.makedirs(folder, exist_ok=True)
    fd, tmp_path = tempfile.mkstemp(dir=folder, prefix=".ledger-", suffix=".tmp")
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as fh:
            for notice_id in sorted(entries):
                fh.write(json.dumps(entries[notice_id], sort_keys=True) + "\n")
        os.replace(tmp_path, path)
    except BaseException:
        if os.path.exists(tmp_path):
            os.unlink(tmp_path)
        raise
