"""Production transport: the only module that touches the network or the
credential.

Two credential routes, in priority order:

1. Connector exchange (the Axiovex deployment route, and the default when
   available): the request URL is built by
   dynamic_credentials.url_with_surrogate_query_param, which places a
   surrogate in the api_key query parameter for the registered
   custom.sam-gov connection. The host application swaps in the real key
   only on approved egress to api.sam.gov. This module never sees that key.
2. Standalone (standard MCP practice for public users): when the
   connector exchange is not available, the key is read from the
   SAM_GOV_API_KEY environment variable and placed in the api_key query
   parameter directly.

Invariant: whichever route supplies it, the key value never appears in
code, documentation, logs, command-line arguments, test fixtures, or the
seen ledger. Redirects are disabled on every request: a redirect would
carry the request away from api.sam.gov, so it aborts the call instead.
"""
from __future__ import annotations

import json
import os
import time
import urllib.error
import urllib.parse
import urllib.request

from .client import API_PATH
from .errors import ScannerError

def _load_exchange():
    """Import the host's connector credential exchange, if it has one.

    The exchange module (dynamic_credentials) is provided by the host
    environment, never by this package: it is importable directly in some
    deployments, and in the Muse deployment it lives in the connector
    setup skill's bin directory (overridable with SAMGOV_CONNECTOR_BIN).
    Standalone installs have no exchange, and the import simply fails.
    """
    import sys

    candidates = []
    override = os.environ.get("SAMGOV_CONNECTOR_BIN")
    if override:
        candidates.append(override)
    candidates.append("/opt/muse/skills/custom-connector-setup/bin")
    for folder in candidates:
        if os.path.isdir(folder) and folder not in sys.path:
            sys.path.insert(0, folder)
    return __import__("dynamic_credentials")


try:  # Connector exchange, present only in hosted deployments.
    _exchange = _load_exchange()
    DynamicCredentialError = _exchange.DynamicCredentialError
    url_with_surrogate_query_param = _exchange.url_with_surrogate_query_param
except Exception:  # Standalone installs have no exchange.
    url_with_surrogate_query_param = None

    class DynamicCredentialError(Exception):
        """Stand-in so error handling reads the same without the exchange."""


CREDENTIAL_NAME = "custom.sam-gov"
ALLOWED_HOSTS = ["api.sam.gov"]
BASE_URL = "https://api.sam.gov" + API_PATH
TIMEOUT_SECONDS = 60
ENV_KEY_NAME = "SAM_GOV_API_KEY"


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        raise ScannerError(
            "upstream_error", "SAM.gov answered with a redirect, which is refused"
        )


def _connector_url(base: str) -> str:
    """Place the connector surrogate on the URL, or raise
    DynamicCredentialError when the exchange cannot supply one."""
    if url_with_surrogate_query_param is None:
        raise DynamicCredentialError("connector exchange is not installed")
    return url_with_surrogate_query_param(
        base, CREDENTIAL_NAME, allowed_hosts=ALLOWED_HOSTS
    )


def build_url(params: dict) -> str:
    """Return the full request URL with the credential placed.

    Tries the connector exchange first; falls back to the SAM_GOV_API_KEY
    environment variable; raises credential_unavailable when neither route
    can supply a key.
    """
    query = urllib.parse.urlencode(params)
    base = f"{BASE_URL}?{query}"
    try:
        return _connector_url(base)
    except DynamicCredentialError:
        pass  # fall through to the standalone environment route
    key = os.environ.get(ENV_KEY_NAME)
    if key:
        return f"{base}&api_key={urllib.parse.quote(key, safe='')}"
    raise ScannerError(
        "credential_unavailable",
        "no SAM.gov API key is available: complete the custom.sam-gov "
        f"connection, or set the {ENV_KEY_NAME} environment variable, "
        "then run the scan again.",
    )


def fetch_json(params: dict) -> dict:
    """GET the opportunities endpoint once (one 5xx retry) and return JSON."""
    url = build_url(params)
    last_error: ScannerError | None = None
    for attempt in range(2):
        request = urllib.request.Request(url, headers={"Accept": "application/json"})
        try:
            with urllib.request.build_opener(NoRedirect()).open(
                request, timeout=TIMEOUT_SECONDS
            ) as response:
                body = response.read().decode("utf-8", errors="replace")
        except ScannerError:
            raise
        except urllib.error.HTTPError as exc:
            if exc.code in (401, 403):
                raise ScannerError(
                    "credential_rejected",
                    f"SAM.gov rejected the API key (HTTP {exc.code})",
                )
            if exc.code == 429:
                raise ScannerError(
                    "rate_limited",
                    "SAM.gov rate limit reached (HTTP 429). No retry in this "
                    "run; the next scheduled scan is the retry.",
                )
            if 500 <= exc.code < 600 and attempt == 0:
                last_error = ScannerError(
                    "upstream_error", f"SAM.gov returned HTTP {exc.code}"
                )
                time.sleep(2)
                continue
            raise ScannerError(
                "upstream_error", f"SAM.gov returned HTTP {exc.code}"
            )
        except (urllib.error.URLError, TimeoutError, OSError) as exc:
            raise ScannerError("upstream_error", f"SAM.gov request failed: {exc}")
        try:
            return json.loads(body)
        except json.JSONDecodeError:
            raise ScannerError(
                "bad_response", "SAM.gov response body was not valid JSON"
            )
    raise last_error or ScannerError("upstream_error", "SAM.gov request failed")
