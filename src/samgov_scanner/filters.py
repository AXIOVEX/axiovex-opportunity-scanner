"""Filter profiles for SAM.gov opportunity scans.

A scan is driven by a FilterProfile: a set of NAICS codes to pull, PSC
codes of interest, the set-aside codes to keep, and the notice types to
request. Profiles are configuration, not code. Load one from a JSON file
with load_profile(), or build one in code.

When no profile is configured, DEFAULT_PROFILE applies no filters at all:
a scan pulls one unfiltered page set and keeps every notice. Callers who
want a standing watch supply their own profile. An example profile ships
at examples/axiovex-profile.json (the registered codes of Axiovex
Systems, LLC, which are public on its published capability statement).

Profile JSON schema (all fields optional):

    {
      "name": "my-profile",
      "naics_codes": ["541611", "541512"],
      "psc_codes": ["R410"],
      "kept_set_asides": ["SBA", null],
      "notice_types": ["o", "k", "r", "p"]
    }

- name: free-text label, used in the scan digest header.
- naics_codes: one API pull per code during a scan. Empty means a single
  pull with no NAICS filter.
- psc_codes: codes of interest, carried for search and reporting. A scan
  does not send a PSC parameter (the SAM.gov API takes one PSC per
  request, and the standing scan keys on NAICS); callers filter on
  pscCode client-side when they need it.
- kept_set_asides: SAM.gov typeOfSetAside codes to keep. The JSON null
  entry means unrestricted notices (no set-aside on the notice). Omit the
  field, or set it to null, to keep every set-aside.
- notice_types: API ptype codes to request (o solicitation, k combined
  synopsis/solicitation, r sources sought, p presolicitation). Empty
  means no type filter.

Scans also apply the profile client-side (FilterProfile.keeps_naics and
keeps_type): the API silently ignores a filter parameter it does not
recognize, so a scan never trusts that the server filtered. See claim
C-13 in the spec.
"""
from __future__ import annotations

import json
from dataclasses import dataclass
from typing import Optional

from .errors import ScannerError

# SAM.gov typeOfSetAside code for a total small business set-aside (FAR 19.5).
SET_ASIDE_SMALL_BUSINESS = "SBA"

# The API takes notice types as ptype codes on the request but reports
# each record's type as a display string. This map is the bridge the
# scan's client-side type guard checks against (spec 001, C-13).
NOTICE_TYPE_DISPLAY = {
    "o": "Solicitation",
    "k": "Combined Synopsis/Solicitation",
    "r": "Sources Sought",
    "p": "Presolicitation",
}


def _display_key(value) -> str:
    return " ".join(str(value or "").split()).lower()

_PROFILE_KEYS = {"name", "naics_codes", "psc_codes", "kept_set_asides", "notice_types"}


@dataclass(frozen=True)
class FilterProfile:
    name: str = "default"
    naics_codes: tuple = ()
    psc_codes: tuple = ()
    # None means keep every set-aside. Otherwise a frozenset of codes where
    # None (and "") stand for an unrestricted notice.
    kept_set_asides: Optional[frozenset] = None
    notice_types: tuple = ()

    def keeps(self, notice: dict) -> bool:
        """True when this profile keeps the notice's set-aside."""
        if self.kept_set_asides is None:
            return True
        return notice.get("typeOfSetAside") in self.kept_set_asides

    def keeps_naics(self, notice: dict) -> bool:
        """Client-side NAICS guard (C-13): True when the profile names no
        NAICS codes, or the notice's naicsCode / naicsCodes list
        intersects the profile's set. Exists because the API silently
        ignores a filter it does not recognize; a scan must not trust
        that the server filtered."""
        if not self.naics_codes:
            return True
        codes = set(notice.get("naicsCodes") or [])
        if notice.get("naicsCode"):
            codes.add(notice["naicsCode"])
        return bool(codes.intersection(self.naics_codes))

    def keeps_type(self, notice: dict) -> bool:
        """Client-side notice-type guard (C-13): True when the profile
        names no notice types, or the notice's display type is one of
        the display names the profile's ptype codes map to."""
        if not self.notice_types:
            return True
        allowed = {
            _display_key(NOTICE_TYPE_DISPLAY[code])
            for code in self.notice_types
            if code in NOTICE_TYPE_DISPLAY
        }
        return _display_key(notice.get("type")) in allowed


# No filters: the default when the caller configures nothing.
DEFAULT_PROFILE = FilterProfile()


def _string_tuple(value, field_name: str) -> tuple:
    if value is None:
        return ()
    if not isinstance(value, list) or not all(
        isinstance(item, str) and item for item in value
    ):
        raise ScannerError(
            "invalid_profile", f"profile field {field_name} must be a list of strings"
        )
    return tuple(value)


def profile_from_dict(data: dict) -> FilterProfile:
    if not isinstance(data, dict):
        raise ScannerError("invalid_profile", "profile must be a JSON object")
    unknown = set(data) - _PROFILE_KEYS
    if unknown:
        raise ScannerError(
            "invalid_profile", f"unknown profile field(s): {', '.join(sorted(unknown))}"
        )
    name = data.get("name", "default")
    if not isinstance(name, str) or not name:
        raise ScannerError("invalid_profile", "profile field name must be a string")
    kept = data.get("kept_set_asides", None)
    kept_set: Optional[frozenset] = None
    if kept is not None:
        if not isinstance(kept, list) or not all(
            item is None or isinstance(item, str) for item in kept
        ):
            raise ScannerError(
                "invalid_profile",
                "profile field kept_set_asides must be a list of strings and/or null",
            )
        # The API reports unrestricted as null or empty; treat both as null.
        kept_set = frozenset(None if item == "" else item for item in kept)
    return FilterProfile(
        name=name,
        naics_codes=_string_tuple(data.get("naics_codes"), "naics_codes"),
        psc_codes=_string_tuple(data.get("psc_codes"), "psc_codes"),
        kept_set_asides=kept_set,
        notice_types=_string_tuple(data.get("notice_types"), "notice_types"),
    )


def load_profile(path: str) -> FilterProfile:
    """Load and validate a filter profile from a JSON file."""
    try:
        with open(path, "r", encoding="utf-8") as fh:
            data = json.load(fh)
    except FileNotFoundError:
        raise ScannerError("invalid_profile", f"profile file not found: {path}")
    except json.JSONDecodeError as exc:
        raise ScannerError("invalid_profile", f"profile file is not valid JSON: {exc}")
    except OSError as exc:
        raise ScannerError("invalid_profile", f"profile file could not be read: {exc}")
    return profile_from_dict(data)
