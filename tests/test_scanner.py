"""Unit tests for the SAM.gov opportunity scanner.

All HTTP and all credential access is mocked. No test makes a network
call and no test holds a real key: the connector exchange is patched to
return a sentinel surrogate URL, and the standalone environment route is
exercised with an obviously fake value. Test IDs map to specs/001
claims.md.
"""
from __future__ import annotations

import io
import json
import os
import re
import sys
import tempfile
import unittest
import urllib.error
from unittest import mock

PROJECT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
sys.path.insert(0, os.path.join(PROJECT, "src"))

from samgov_scanner import client, filters, ledger, scan, transport  # noqa: E402
from samgov_scanner.errors import ScannerError  # noqa: E402

try:  # The host's connector exchange, when the environment provides one.
    _connector_bin = "/opt/muse/skills/custom-connector-setup/bin"
    if os.path.isdir(_connector_bin):
        sys.path.insert(0, _connector_bin)
    from dynamic_credentials import DynamicCredentialError
except Exception:  # Standalone checkouts: use the transport's stand-in.
    from samgov_scanner.transport import DynamicCredentialError  # noqa: E402


def raw_notice(notice_id="N1", **overrides):
    raw = {
        "noticeId": notice_id,
        "title": f"Notice {notice_id}",
        "solicitationNumber": "SOL-1",
        "department": "DEPT OF TEST",
        "subTier": "Test Agency",
        "fullParentPathName": "DEPT OF TEST.Test Agency.Division of Examples",
        "postedDate": "2026-12-20T00:00:00Z",
        "type": "Solicitation",
        "typeOfSetAside": "SBA",
        "naicsCode": "541611",
        "classificationCode": "R410",
        "active": True,
        "responseDeadLine": "2027-01-15T17:00:00Z",
        "uiLink": f"https://sam.gov/opp/{notice_id}",
    }
    raw.update(overrides)
    return raw


def payload(records, total=None):
    return {
        "totalRecords": len(records) if total is None else total,
        "limit": 1000,
        "offset": 0,
        "opportunitiesData": records,
    }


def recording_fetch(handler):
    calls = []

    def fetch(params):
        calls.append(dict(params))
        return handler(params)

    return fetch, calls


class TestWindowsAndParams(unittest.TestCase):
    def test_tc1a_iso_dates_convert(self):
        params = client.build_params("2026-12-01", "2026-12-28")
        self.assertEqual(params["postedFrom"], "12/01/2026")
        self.assertEqual(params["postedTo"], "12/28/2026")

    def test_tc1b_reversed_range_rejected_before_any_call(self):
        fetch, calls = recording_fetch(lambda p: payload([]))
        with self.assertRaises(ScannerError) as ctx:
            client.search(fetch, "2026-12-28", "2026-12-01")
        self.assertEqual(ctx.exception.code, "invalid_window")
        self.assertEqual(calls, [])

    def test_tc1c_over_one_year_rejected(self):
        with self.assertRaises(ScannerError) as ctx:
            client.validate_window("2025-01-01", "2026-12-31")
        self.assertEqual(ctx.exception.code, "invalid_window")

    def test_tc2a_full_filter_set(self):
        params = client.build_params(
            "2026-12-01",
            "2026-12-28",
            naics_code="541611",
            psc_code="R410",
            set_aside="SBA",
            notice_types=["o", "k"],
            keyword="training",
            state="MI",
            limit=50,
            offset=5,
        )
        self.assertEqual(
            params,
            {
                "postedFrom": "12/01/2026",
                "postedTo": "12/28/2026",
                "limit": 50,
                "offset": 5,
                "ncode": "541611",
                "ccode": "R410",
                "typeOfSetAside": "SBA",
                "ptype": "o,k",
                "title": "training",
                "state": "MI",
            },
        )

    def test_tc2b_minimal_params_only(self):
        params = client.build_params("2026-12-01", "2026-12-28")
        self.assertEqual(set(params), {"postedFrom", "postedTo", "limit", "offset"})

    def test_tc2c_limit_clamped(self):
        self.assertEqual(client.build_params("2026-12-01", "2026-12-02", limit=5000)["limit"], 1000)
        self.assertEqual(client.build_params("2026-12-01", "2026-12-02", limit=0)["limit"], 1)


class FakeResponse:
    def __init__(self, body: bytes):
        self._body = body

    def __enter__(self):
        return self

    def __exit__(self, *exc):
        return False

    def read(self):
        return self._body


class FakeOpener:
    def __init__(self, response=None, error=None):
        self.urls = []
        self._response = response
        self._error = error

    def open(self, request, timeout=None):
        self.urls.append(request.full_url)
        if self._error is not None:
            raise self._error
        return self._response


SENTINEL_URL = "https://api.sam.gov/opportunities/v2/search?api_key=hsurr:SENTINEL"


def patch_exchange(testcase, replacement):
    patcher = mock.patch.object(
        transport, "url_with_surrogate_query_param", replacement
    )
    patcher.start()
    testcase.addCleanup(patcher.stop)
    return patcher


def patch_opener(testcase, opener):
    patcher = mock.patch.object(
        transport.urllib.request, "build_opener", lambda *a, **k: opener
    )
    patcher.start()
    testcase.addCleanup(patcher.stop)
    return patcher


class TestTransport(unittest.TestCase):
    def setUp(self):
        # The standalone route must start empty unless a test sets it.
        env = mock.patch.dict(os.environ)
        env.start()
        self.addCleanup(env.stop)
        os.environ.pop("SAM_GOV_API_KEY", None)

    def test_tc3a_exchange_url_is_the_one_fetched(self):
        seen = {}

        def fake_exchange(url, name, allowed_hosts=None):
            seen["url"] = url
            seen["name"] = name
            seen["hosts"] = allowed_hosts
            return SENTINEL_URL

        patch_exchange(self, fake_exchange)
        opener = FakeOpener(FakeResponse(b'{"totalRecords": 0, "opportunitiesData": []}'))
        patch_opener(self, opener)
        result = transport.fetch_json({"postedFrom": "12/01/2026", "postedTo": "12/28/2026", "limit": 1, "offset": 0})
        self.assertEqual(result["totalRecords"], 0)
        self.assertEqual(opener.urls, [SENTINEL_URL])
        self.assertEqual(seen["name"], "custom.sam-gov")
        self.assertEqual(seen["hosts"], ["api.sam.gov"])
        self.assertNotIn("hsurr:", seen["url"])  # key param added by exchange only

    def test_tc3b_key_invariant_in_source(self):
        # Amended C-3 invariant: the key VALUE is read only in transport.py
        # (connector exchange, or the SAM_GOV_API_KEY environment variable),
        # no other module reads that variable or builds an api_key
        # parameter, and no file carries a key-shaped literal assignment.
        read_pattern = re.compile(
            r"""environ(?:\.get)?\s*\(?\s*\[?\s*["']SAM_GOV_API_KEY"""
        )
        literal_pattern = re.compile(r"""SAM_GOV_API_KEY\s*=\s*["'][^"']+["']""")
        transport_path = os.path.abspath(transport.__file__)
        roots = [
            os.path.join(PROJECT, "src", "samgov_scanner"),
            os.path.join(PROJECT, "bin"),
        ]
        for root in roots:
            for name in os.listdir(root):
                if not name.endswith(".py"):
                    continue
                path = os.path.join(root, name)
                with open(path, encoding="utf-8") as fh:
                    text = fh.read()
                self.assertIsNone(literal_pattern.search(text), name)
                if os.path.abspath(path) == transport_path:
                    continue
                self.assertIsNone(read_pattern.search(text), name)
                self.assertNotIn("api_key=", text, name)

    def test_tc3c_env_route_used_when_exchange_unavailable(self):
        def failing_exchange(url, name, allowed_hosts=None):
            raise DynamicCredentialError("no credential registered")

        patch_exchange(self, failing_exchange)
        os.environ["SAM_GOV_API_KEY"] = "test-key-not-a-real-key"
        opener = FakeOpener(FakeResponse(b'{"totalRecords": 0, "opportunitiesData": []}'))
        patch_opener(self, opener)
        result = transport.fetch_json({"limit": 1})
        self.assertEqual(result["totalRecords"], 0)
        self.assertEqual(len(opener.urls), 1)
        self.assertTrue(opener.urls[0].startswith("https://api.sam.gov/"))
        self.assertIn("api_key=test-key-not-a-real-key", opener.urls[0])

    def test_tc3d_connector_preferred_over_env(self):
        patch_exchange(self, lambda url, name, allowed_hosts=None: SENTINEL_URL)
        os.environ["SAM_GOV_API_KEY"] = "test-key-not-a-real-key"
        opener = FakeOpener(FakeResponse(b'{"totalRecords": 0, "opportunitiesData": []}'))
        patch_opener(self, opener)
        transport.fetch_json({"limit": 1})
        self.assertEqual(opener.urls, [SENTINEL_URL])

    def test_tc3e_no_route_available_is_credential_unavailable(self):
        patcher = mock.patch.object(
            transport, "url_with_surrogate_query_param", None
        )
        patcher.start()
        self.addCleanup(patcher.stop)
        opener = FakeOpener(FakeResponse(b"{}"))
        patch_opener(self, opener)
        with self.assertRaises(ScannerError) as ctx:
            transport.fetch_json({"limit": 1})
        self.assertEqual(ctx.exception.code, "credential_unavailable")
        self.assertEqual(opener.urls, [])

    def test_tc4_redirect_refused(self):
        handler = transport.NoRedirect()
        with self.assertRaises(ScannerError):
            handler.redirect_request(None, None, None, 302, None, "https://example.com/")

    def test_tc10a_429_maps_and_does_not_retry(self):
        patch_exchange(self, lambda url, name, allowed_hosts=None: SENTINEL_URL)
        error = urllib.error.HTTPError(SENTINEL_URL, 429, "Too Many", {}, io.BytesIO(b""))
        opener = FakeOpener(error=error)
        patch_opener(self, opener)
        with self.assertRaises(ScannerError) as ctx:
            transport.fetch_json({"limit": 1})
        self.assertEqual(ctx.exception.code, "rate_limited")
        self.assertEqual(len(opener.urls), 1)

    def test_tc10b_401_maps_to_credential_rejected(self):
        patch_exchange(self, lambda url, name, allowed_hosts=None: SENTINEL_URL)
        error = urllib.error.HTTPError(SENTINEL_URL, 401, "Denied", {}, io.BytesIO(b""))
        patch_opener(self, FakeOpener(error=error))
        with self.assertRaises(ScannerError) as ctx:
            transport.fetch_json({"limit": 1})
        self.assertEqual(ctx.exception.code, "credential_rejected")

    def test_tc10c_surrogate_failure_maps_and_never_fetches(self):
        def failing_exchange(url, name, allowed_hosts=None):
            raise DynamicCredentialError("no credential registered")

        patch_exchange(self, failing_exchange)
        opener = FakeOpener(FakeResponse(b"{}"))
        patch_opener(self, opener)
        with self.assertRaises(ScannerError) as ctx:
            transport.fetch_json({"limit": 1})
        self.assertEqual(ctx.exception.code, "credential_unavailable")
        self.assertEqual(opener.urls, [])


class TestSearch(unittest.TestCase):
    def test_tc5_pagination_reads_everything(self):
        pages = {
            0: payload([raw_notice("A"), raw_notice("B")], total=3),
            2: payload([raw_notice("C")], total=3),
        }
        fetch, calls = recording_fetch(lambda p: pages[p["offset"]])
        result = client.search_all_pages(
            fetch, "2026-12-01", "2026-12-28", naics_code="541611", page_size=2
        )
        self.assertEqual(result["returned"], 3)
        self.assertEqual(result["requestsUsed"], 2)
        self.assertEqual([c["offset"] for c in calls], [0, 2])

    def test_tc6_multi_naics_merges_and_dedupes(self):
        by_code = {
            "541611": payload([raw_notice("A"), raw_notice("B")]),
            "541512": payload([raw_notice("B"), raw_notice("C")]),
        }
        fetch, calls = recording_fetch(lambda p: by_code[p["ncode"]])
        result = client.search(
            fetch, "2026-12-01", "2026-12-28", naics_codes=["541611", "541512"]
        )
        ids = sorted(n["noticeId"] for n in result["notices"])
        self.assertEqual(ids, ["A", "B", "C"])
        self.assertEqual(result["requestsUsed"], 2)


def scan_fetch(records_by_code):
    def handler(params):
        return payload(records_by_code.get(params.get("ncode"), []))

    return recording_fetch(handler)


TEST_PROFILE = filters.FilterProfile(
    name="test",
    naics_codes=("541611",),
    psc_codes=("R410",),
    kept_set_asides=frozenset({"SBA", None}),
    notice_types=("o", "k", "r", "p"),
)


class TestScanAndLedger(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.ledger_path = os.path.join(self.tmp.name, "seen.jsonl")

    def tearDown(self):
        self.tmp.cleanup()

    def run_scan(self, fetch, today="2026-12-28", profile=TEST_PROFILE):
        return scan.run_scan(
            fetch,
            posted_from="2026-12-21",
            posted_to="2026-12-28",
            ledger_path=self.ledger_path,
            today=today,
            profile=profile,
        )

    def test_tc7a_first_scan_all_new(self):
        fetch, _ = scan_fetch({"541611": [raw_notice("A"), raw_notice("B")]})
        result = self.run_scan(fetch)
        self.assertEqual(result["newCount"], 2)
        self.assertEqual(result["updatedCount"], 0)
        entries = ledger.load_ledger(self.ledger_path)
        self.assertEqual(entries["A"]["firstSeen"], "2026-12-28")

    def test_tc7b_repeat_scan_is_empty(self):
        fetch, _ = scan_fetch({"541611": [raw_notice("A")]})
        self.run_scan(fetch)
        fetch2, _ = scan_fetch({"541611": [raw_notice("A")]})
        result = self.run_scan(fetch2)
        self.assertEqual(result["newCount"], 0)
        self.assertEqual(result["updatedCount"], 0)

    def test_tc8a_updated_date_advance(self):
        fetch, _ = scan_fetch({"541611": [raw_notice("A", updatedDate="2026-12-21T00:00:00Z")]})
        self.run_scan(fetch)
        fetch2, _ = scan_fetch({"541611": [raw_notice("A", updatedDate="2026-12-27T00:00:00Z")]})
        result = self.run_scan(fetch2, today="2026-12-29")
        self.assertEqual([n["noticeId"] for n in result["updated"]], ["A"])
        entry = ledger.load_ledger(self.ledger_path)["A"]
        self.assertEqual(entry["firstSeen"], "2026-12-28")
        self.assertEqual(entry["lastUpdated"], "2026-12-27T00:00:00Z")

    def test_tc8b_hash_only_change(self):
        fetch, _ = scan_fetch({"541611": [raw_notice("A")]})
        self.run_scan(fetch)
        fetch2, _ = scan_fetch({"541611": [raw_notice("A", title="Revised title")]})
        result = self.run_scan(fetch2)
        self.assertEqual([n["noticeId"] for n in result["updated"]], ["A"])

    def test_tc9_set_aside_gate_and_notice_types(self):
        records = [
            raw_notice("KEEP-SBA"),
            raw_notice("KEEP-OPEN", typeOfSetAside=None),
            raw_notice("DROP-8A", typeOfSetAside="8A"),
        ]
        fetch, calls = scan_fetch({"541611": records})
        result = self.run_scan(fetch)
        ids = sorted(n["noticeId"] for n in result["new"])
        self.assertEqual(ids, ["KEEP-OPEN", "KEEP-SBA"])
        self.assertTrue(calls)
        for call in calls:
            self.assertEqual(call["ptype"], "o,k,r,p")
            self.assertNotIn("typeOfSetAside", call)

    def test_tc12d_default_profile_applies_no_filters(self):
        fetch, calls = scan_fetch({None: [raw_notice("ANY", typeOfSetAside="8A")]})
        result = self.run_scan(fetch, profile=None)
        self.assertEqual(result["profile"], "default")
        self.assertEqual([n["noticeId"] for n in result["new"]], ["ANY"])
        self.assertEqual(len(calls), 1)
        self.assertNotIn("ncode", calls[0])
        self.assertNotIn("ptype", calls[0])


class TestScanGuards(unittest.TestCase):
    """C-13: the scan's client-side guards and agency derivation."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.ledger_path = os.path.join(self.tmp.name, "seen.jsonl")

    def tearDown(self):
        self.tmp.cleanup()

    def run_scan(self, fetch, profile=TEST_PROFILE):
        return scan.run_scan(
            fetch,
            posted_from="2026-12-21",
            posted_to="2026-12-28",
            ledger_path=self.ledger_path,
            today="2026-12-28",
            profile=profile,
        )

    def test_tc13a_mixed_naics_pull_is_guarded(self):
        records = [
            raw_notice("ON-CODE"),
            raw_notice("OFF-CODE", naicsCode="332919", naicsCodes=["332919"]),
            raw_notice("LIST-CODE", naicsCode=None, naicsCodes=["541611"]),
        ]
        fetch, _ = scan_fetch({"541611": records})
        result = self.run_scan(fetch)
        ids = sorted(n["noticeId"] for n in result["new"])
        self.assertEqual(ids, ["LIST-CODE", "ON-CODE"])
        self.assertEqual(result["guardDropped"], 1)
        entries = ledger.load_ledger(self.ledger_path)
        self.assertNotIn("OFF-CODE", entries)

    def test_tc13b_off_profile_types_are_dropped(self):
        records = [
            raw_notice("SOL", type="Solicitation"),
            raw_notice("SS", type="sources sought"),
            raw_notice("AWARD", type="Award Notice"),
            raw_notice("JUST", type="Justification"),
        ]
        fetch, _ = scan_fetch({"541611": records})
        result = self.run_scan(fetch)
        ids = sorted(n["noticeId"] for n in result["new"])
        self.assertEqual(ids, ["SOL", "SS"])
        self.assertEqual(result["guardDropped"], 2)

    def test_tc13c_agency_from_full_parent_path(self):
        notice = client.normalize_notice(raw_notice("A"))
        self.assertEqual(notice["agency"], "Dept of Test / Test Agency")
        self.assertEqual(notice["naicsCodes"], ["541611"])
        dhs = client.normalize_notice(
            raw_notice(
                "B",
                fullParentPathName=(
                    "HOMELAND SECURITY, DEPARTMENT OF."
                    "US CUSTOMS AND BORDER PROTECTION.OFFICE OF ACQUISITION"
                ),
            )
        )
        self.assertEqual(
            dhs["agency"],
            "Homeland Security, Department of / US Customs and Border Protection",
        )

    def test_tc13c_agency_fallback_without_path(self):
        raw = raw_notice("C")
        del raw["fullParentPathName"]
        notice = client.normalize_notice(raw)
        self.assertEqual(notice["agency"], "DEPT OF TEST / Test Agency")


class TestProfiles(unittest.TestCase):
    def test_tc12a_axiovex_example_profile(self):
        path = os.path.join(PROJECT, "examples", "axiovex-profile.json")
        profile = filters.load_profile(path)
        self.assertEqual(profile.name, "axiovex")
        self.assertEqual(len(profile.naics_codes), 9)
        self.assertIn("541611", profile.naics_codes)
        self.assertEqual(len(profile.psc_codes), 9)
        self.assertEqual(profile.kept_set_asides, frozenset({"SBA", None}))
        self.assertEqual(profile.notice_types, ("o", "k", "r", "p"))

    def test_tc12b_default_profile_keeps_everything(self):
        profile = filters.DEFAULT_PROFILE
        self.assertEqual(profile.naics_codes, ())
        self.assertIsNone(profile.kept_set_asides)
        self.assertTrue(profile.keeps({"typeOfSetAside": "8A"}))
        self.assertTrue(profile.keeps({"typeOfSetAside": None}))

    def test_tc12c_invalid_profiles_rejected(self):
        with self.assertRaises(ScannerError) as ctx:
            filters.profile_from_dict({"bogus_field": 1})
        self.assertEqual(ctx.exception.code, "invalid_profile")
        with self.assertRaises(ScannerError):
            filters.profile_from_dict({"kept_set_asides": "SBA"})
        with self.assertRaises(ScannerError):
            filters.profile_from_dict({"naics_codes": "541611"})
        with self.assertRaises(ScannerError):
            filters.load_profile("/nonexistent/profile.json")
        with tempfile.NamedTemporaryFile(
            "w", suffix=".json", delete=False
        ) as fh:
            fh.write("{not json")
            bad_path = fh.name
        try:
            with self.assertRaises(ScannerError):
                filters.load_profile(bad_path)
        finally:
            os.unlink(bad_path)


class TestDigest(unittest.TestCase):
    def test_tc11_digest_shape(self):
        notice = client.normalize_notice(raw_notice("A"))
        result = {
            "profile": "test",
            "window": {"postedFrom": "2026-12-21", "postedTo": "2026-12-28"},
            "requestsUsed": 9,
            "totalFetched": 1,
            "newCount": 1,
            "updatedCount": 0,
            "new": [notice],
            "updated": [],
        }
        text = scan.render_digest(result)
        self.assertIn("Notice A", text)
        self.assertIn("Dept of Test / Test Agency", text)
        self.assertIn("541611", text)
        self.assertIn("2027-01-15", text)
        self.assertIn("https://sam.gov/opp/A", text)

    def test_tc11_empty_digest(self):
        result = {
            "profile": "test",
            "window": {"postedFrom": "2026-12-21", "postedTo": "2026-12-28"},
            "requestsUsed": 9,
            "totalFetched": 0,
            "newCount": 0,
            "updatedCount": 0,
            "new": [],
            "updated": [],
        }
        self.assertIn("No new or updated notices.", scan.render_digest(result))


if __name__ == "__main__":
    unittest.main()
