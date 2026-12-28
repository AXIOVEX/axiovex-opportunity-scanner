package samgov

// Production transport: the only code in the suite that touches the
// SAM.gov network path or the SAM.gov credential.
//
// Two credential routes, in priority order:
//
//  1. Connector exchange (the Axiovex deployment route, and the
//     default when available): the transport asks the host's
//     credential service (authd, over its unix socket) for the
//     registered custom.sam-gov credential and receives only an
//     "hsurr:" surrogate, which it places in the api_key query
//     parameter. The host swaps in the real key only on approved
//     egress to api.sam.gov. This code never sees that key. The
//     exchange protocol is the one the host's dynamic_credentials
//     helper speaks: POST /v1/credentials/surrogate with
//     {"name": "custom.sam-gov"}; the returned entry's placement
//     names the query parameter.
//  2. Standalone (standard MCP practice for public users): when the
//     connector exchange is not available, the key is read from the
//     SAM_GOV_API_KEY environment variable and placed in the api_key
//     query parameter directly.
//
// Invariant: whichever route supplies it, the key value never appears
// in code, documentation, logs, command-line arguments, test
// fixtures, or the seen ledger. Redirects are disabled on every
// request: a redirect would carry the request away from api.sam.gov,
// so it aborts the call instead.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/apierrors"
)

// CredentialName is the registered connector credential for SAM.gov.
const CredentialName = "custom.sam-gov"

// AllowedHosts is the only host the credential may be sent to.
var AllowedHosts = []string{"api.sam.gov"}

// DefaultBaseURL is the Get Opportunities v2 search endpoint.
const DefaultBaseURL = "https://api.sam.gov" + APIPath

// EnvKeyName is the standalone-route environment variable. This file
// is the only place in the suite that reads it.
const EnvKeyName = "SAM_GOV_API_KEY"

const timeoutSeconds = 60

var errRedirectRefused = errors.New("redirect refused")

// ExchangeFunc places the connector surrogate on a URL, or returns an
// error when the exchange cannot supply one.
type ExchangeFunc func(rawURL string) (string, error)

// Transport fetches SAM.gov requests with the credential placed.
type Transport struct {
	BaseURL     string
	HTTPClient  *http.Client
	Exchange    ExchangeFunc
	AuthdSocket string // used by the default exchange; overridable in tests
	RetryDelay  time.Duration
}

// NewTransport builds the production transport.
func NewTransport() *Transport {
	t := &Transport{
		BaseURL:     DefaultBaseURL,
		AuthdSocket: authdSocketPath(),
		RetryDelay:  2 * time.Second,
	}
	// The default transport's 10-second TLS handshake timeout is too
	// tight for this API's egress path (a single Python call took
	// ~17s end to end at verification time), so the handshake and
	// response-header waits get explicit room inside the client's
	// overall 60-second timeout.
	httpTransport := http.DefaultTransport.(*http.Transport).Clone()
	httpTransport.TLSHandshakeTimeout = 30 * time.Second
	httpTransport.ResponseHeaderTimeout = 45 * time.Second
	t.HTTPClient = &http.Client{
		Timeout:   timeoutSeconds * time.Second,
		Transport: httpTransport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return errRedirectRefused
		},
	}
	t.Exchange = t.authdExchange
	return t
}

func authdSocketPath() string {
	if path := os.Getenv("JARVIS_AUTHD_SOCK"); path != "" {
		return path
	}
	return "/run/hatch/auth/authd.sock"
}

// FetchJSON GETs the opportunities endpoint (one 5xx retry) and
// returns the decoded JSON object.
func (t *Transport) FetchJSON(params map[string]string) (map[string]any, error) {
	fullURL, err := t.buildURL(params)
	if err != nil {
		return nil, err
	}
	var lastError error
	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequest(http.MethodGet, fullURL, nil)
		if err != nil {
			return nil, apierrors.New("upstream_error", fmt.Sprintf("SAM.gov request failed: %v", err))
		}
		req.Header.Set("Accept", "application/json")
		resp, err := t.HTTPClient.Do(req)
		if err != nil {
			if errors.Is(err, errRedirectRefused) {
				return nil, apierrors.New("upstream_error",
					"SAM.gov answered with a redirect, which is refused")
			}
			// Unwrap *url.Error (possibly nested): its text embeds
			// the request URL, which carries the credential
			// parameter. Error text must never carry the key (or
			// its surrogate).
			var urlErr *url.Error
			for errors.As(err, &urlErr) {
				err = urlErr.Err
			}
			return nil, apierrors.New("upstream_error", fmt.Sprintf("SAM.gov request failed: %v", err))
		}
		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			return nil, apierrors.New("upstream_error", fmt.Sprintf("SAM.gov request failed: %v", readErr))
		}
		switch {
		case resp.StatusCode == 401 || resp.StatusCode == 403:
			return nil, apierrors.New("credential_rejected",
				fmt.Sprintf("SAM.gov rejected the API key (HTTP %d)", resp.StatusCode))
		case resp.StatusCode == 429:
			return nil, apierrors.New("rate_limited",
				"SAM.gov rate limit reached (HTTP 429). No retry in this run; the next scheduled scan is the retry.")
		case resp.StatusCode >= 500 && resp.StatusCode < 600 && attempt == 0:
			lastError = apierrors.New("upstream_error",
				fmt.Sprintf("SAM.gov returned HTTP %d", resp.StatusCode))
			time.Sleep(t.RetryDelay)
			continue
		case resp.StatusCode != 200:
			return nil, apierrors.New("upstream_error",
				fmt.Sprintf("SAM.gov returned HTTP %d", resp.StatusCode))
		}
		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err != nil {
			return nil, apierrors.New("bad_response", "SAM.gov response body was not valid JSON")
		}
		return payload, nil
	}
	if lastError != nil {
		return nil, lastError
	}
	return nil, apierrors.New("upstream_error", "SAM.gov request failed")
}

// buildURL returns the full request URL with the credential placed.
// It tries the connector exchange first, falls back to the
// SAM_GOV_API_KEY environment variable, and fails with
// credential_unavailable when neither route can supply a key.
func (t *Transport) buildURL(params map[string]string) (string, error) {
	values := url.Values{}
	for key, value := range params {
		values.Set(key, value)
	}
	base := t.BaseURL + "?" + values.Encode()
	if t.Exchange != nil {
		if exchanged, err := t.Exchange(base); err == nil {
			return exchanged, nil
		}
	}
	key := os.Getenv(EnvKeyName)
	if key != "" {
		return base + "&api_key=" + url.QueryEscape(key), nil
	}
	return "", apierrors.New("credential_unavailable",
		"no SAM.gov API key is available: complete the custom.sam-gov connection, or set the "+
			EnvKeyName+" environment variable, then run the scan again.")
}

// authdExchange is the default connector exchange: it asks authd for
// the custom.sam-gov surrogate and places it on the URL per the
// entry's query_param placement.
func (t *Transport) authdExchange(rawURL string) (string, error) {
	if err := ensureAllowedURL(rawURL, AllowedHosts); err != nil {
		return "", err
	}
	entry, err := authdCredentialEntry(t.AuthdSocket, CredentialName, "access_token")
	if err != nil {
		return "", err
	}
	placement, ok := entry["placement"].(map[string]any)
	if !ok {
		return "", fmt.Errorf("credential placement is not an object: %v", entry["placement"])
	}
	param, ok := placement["query_param"].(string)
	if !ok || param == "" {
		return "", fmt.Errorf("credential is not query_param: %v", entry["placement"])
	}
	surrogate, _ := entry["surrogate"].(string)
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	query := parsed.Query()
	query.Add(param, surrogate)
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

func ensureAllowedURL(rawURL string, allowedHosts []string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return err
	}
	if parsed.Scheme != "https" {
		return fmt.Errorf("refusing authenticated request over %s; the credential is swapped in only on https:// requests", parsed.Scheme)
	}
	host := strings.ToLower(parsed.Hostname())
	for _, allowed := range allowedHosts {
		if host == strings.ToLower(allowed) {
			return nil
		}
	}
	return fmt.Errorf("refusing authenticated request to %s; allowed hosts: %s",
		host, strings.Join(allowedHosts, ", "))
}

// authdCredentialEntry fetches one surrogated credential entry from
// authd over its unix socket. It returns only the surrogate entry; the
// real credential never leaves the host's credential service.
func authdCredentialEntry(socketPath, credentialName, entryName string) (map[string]any, error) {
	body, err := json.Marshal(map[string]string{"name": credentialName})
	if err != nil {
		return nil, err
	}
	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var dialer net.Dialer
				return dialer.DialContext(ctx, "unix", socketPath)
			},
		},
	}
	req, err := http.NewRequest(http.MethodPost,
		"http://authd.local/v1/credentials/surrogate", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("authd surrogate request failed: %w", err)
	}
	defer resp.Body.Close()
	text, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("authd /v1/credentials/surrogate returned HTTP %d: %s",
			resp.StatusCode, strings.TrimSpace(string(text)))
	}
	var payload struct {
		Credentials []map[string]any `json:"credentials"`
	}
	if err := json.Unmarshal(text, &payload); err != nil {
		return nil, errors.New("authd surrogate response was not JSON")
	}
	for _, entry := range payload.Credentials {
		if entry["name"] != entryName {
			continue
		}
		surrogate, _ := entry["surrogate"].(string)
		if !strings.HasPrefix(strings.TrimSpace(surrogate), "hsurr:") {
			return nil, fmt.Errorf("authd returned a non-surrogate value for %s:%s", credentialName, entryName)
		}
		entry["surrogate"] = strings.TrimSpace(surrogate)
		return entry, nil
	}
	return nil, fmt.Errorf("missing %s surrogate for credential %s", entryName, credentialName)
}
