package samgov

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/apierrors"
)

const sentinelURL = "https://api.sam.gov/opportunities/v2/search?api_key=hsurr:SENTINEL"

type roundTripperFunc func(req *http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func cannedResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func testTransport(rt http.RoundTripper) *Transport {
	return &Transport{
		BaseURL: DefaultBaseURL,
		HTTPClient: &http.Client{
			Transport: rt,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return errRedirectRefused
			},
		},
		RetryDelay: 0,
	}
}

var testParams = map[string]string{
	"postedFrom": "12/01/2026", "postedTo": "12/28/2026", "limit": "1", "offset": "0",
}

// fakeAuthd serves the authd surrogate endpoint on a unix socket and
// records the request bodies it receives.
func fakeAuthd(t *testing.T) (socketPath string, bodies *[]string) {
	t.Helper()
	socketPath = filepath.Join(t.TempDir(), "authd.sock")
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		t.Fatal(err)
	}
	seen := []string{}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/credentials/surrogate", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		seen = append(seen, string(body))
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"credentials":[{"name":"access_token","surrogate":"hsurr:SENTINEL","placement":{"query_param":"api_key"}}]}`)
	})
	server := &http.Server{Handler: mux}
	go server.Serve(listener)
	t.Cleanup(func() { server.Close() })
	return socketPath, &seen
}

// TC-3a: with the connector exchange available, the URL it produces
// (surrogate placed by authd) is exactly the URL fetched, and the
// exchange is asked for the custom.sam-gov credential.
func TestTC3aExchangeURLIsFetched(t *testing.T) {
	socketPath, bodies := fakeAuthd(t)
	var fetched []string
	tr := testTransport(roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		fetched = append(fetched, req.URL.String())
		return cannedResponse(200, `{"totalRecords": 0, "opportunitiesData": []}`), nil
	}))
	tr.AuthdSocket = socketPath
	tr.Exchange = tr.authdExchange

	result, err := tr.FetchJSON(testParams)
	if err != nil {
		t.Fatal(err)
	}
	if result["totalRecords"].(float64) != 0 {
		t.Errorf("totalRecords = %v", result["totalRecords"])
	}
	if len(fetched) != 1 {
		t.Fatalf("fetched = %v", fetched)
	}
	if !strings.HasPrefix(fetched[0], "https://api.sam.gov/opportunities/v2/search?") {
		t.Errorf("fetched URL = %s", fetched[0])
	}
	if !strings.Contains(fetched[0], "api_key=hsurr%3ASENTINEL") {
		t.Errorf("fetched URL lacks the surrogate: %s", fetched[0])
	}
	if len(*bodies) != 1 || !strings.Contains((*bodies)[0], `"name":"custom.sam-gov"`) {
		t.Errorf("authd request bodies = %v, want the custom.sam-gov lookup", *bodies)
	}
}

// TC-3b: the C-3 invariant over the Go sources: the key value is read
// only in transport.go (connector exchange, or the SAM_GOV_API_KEY
// environment variable), no other file reads that variable or builds
// an api_key parameter, and no non-test source outside transport.go
// mentions one.
func TestTC3bKeyInvariantInSource(t *testing.T) {
	root := filepath.Join("..", "..")
	envRead := regexp.MustCompile(`(Getenv|LookupEnv)\(\s*"SAM_GOV_API_KEY"`)
	transportPath := filepath.Join(root, "internal", "samgov", "transport.go")
	for _, dir := range []string{"internal", "cmd"} {
		err := filepath.Walk(filepath.Join(root, dir), func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			text := string(data)
			if filepath.Clean(path) == filepath.Clean(transportPath) {
				return nil
			}
			if envRead.MatchString(text) {
				t.Errorf("%s reads SAM_GOV_API_KEY outside the transport", path)
			}
			if strings.Contains(text, "api_key") {
				t.Errorf("%s mentions api_key outside the transport", path)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// TC-3c: when the exchange is unavailable, the environment route is
// used and the key lands on the api.sam.gov URL.
func TestTC3cEnvRouteWhenExchangeUnavailable(t *testing.T) {
	t.Setenv("SAM_GOV_API_KEY", "test-key-not-a-real-key")
	var fetched []string
	tr := testTransport(roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		fetched = append(fetched, req.URL.String())
		return cannedResponse(200, `{"totalRecords": 0, "opportunitiesData": []}`), nil
	}))
	tr.Exchange = func(string) (string, error) { return "", io.ErrClosedPipe }

	if _, err := tr.FetchJSON(testParams); err != nil {
		t.Fatal(err)
	}
	if len(fetched) != 1 {
		t.Fatalf("fetched = %v", fetched)
	}
	if !strings.HasPrefix(fetched[0], "https://api.sam.gov/") {
		t.Errorf("fetched URL = %s", fetched[0])
	}
	if !strings.Contains(fetched[0], "api_key=test-key-not-a-real-key") {
		t.Errorf("fetched URL lacks the env key: %s", fetched[0])
	}
}

// TC-3d: the connector route is preferred over the environment.
func TestTC3dConnectorPreferredOverEnv(t *testing.T) {
	t.Setenv("SAM_GOV_API_KEY", "test-key-not-a-real-key")
	var fetched []string
	tr := testTransport(roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		fetched = append(fetched, req.URL.String())
		return cannedResponse(200, `{"totalRecords": 0, "opportunitiesData": []}`), nil
	}))
	tr.Exchange = func(string) (string, error) { return sentinelURL, nil }
	if _, err := tr.FetchJSON(testParams); err != nil {
		t.Fatal(err)
	}
	if len(fetched) != 1 || fetched[0] != sentinelURL {
		t.Errorf("fetched = %v, want exactly the sentinel URL", fetched)
	}
}

// TC-3e / TC-10c: with no route available, the error is
// credential_unavailable and nothing is fetched.
func TestTC3eNoRouteAvailable(t *testing.T) {
	t.Setenv("SAM_GOV_API_KEY", "")
	calls := 0
	tr := testTransport(roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		return cannedResponse(200, `{}`), nil
	}))
	// Exchange left nil: no connector route at all.
	_, err := tr.FetchJSON(testParams)
	if ae, ok := apierrors.As(err); !ok || ae.Code != "credential_unavailable" {
		t.Fatalf("err = %v, want credential_unavailable", err)
	}
	// A failing exchange maps the same way.
	tr.Exchange = func(string) (string, error) { return "", io.ErrClosedPipe }
	_, err = tr.FetchJSON(testParams)
	if ae, ok := apierrors.As(err); !ok || ae.Code != "credential_unavailable" {
		t.Fatalf("err = %v, want credential_unavailable", err)
	}
	if calls != 0 {
		t.Errorf("calls = %d, want 0 (never fetch unauthenticated)", calls)
	}
}

// TC-4: a redirect aborts the call instead of being followed.
func TestTC4RedirectRefused(t *testing.T) {
	t.Setenv("SAM_GOV_API_KEY", "test-key-not-a-real-key")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/elsewhere" {
			io.WriteString(w, `{"totalRecords": 0, "opportunitiesData": []}`)
			return
		}
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
	}))
	defer server.Close()
	tr := testTransport(nil)
	tr.BaseURL = server.URL + "/opportunities/v2/search"
	tr.HTTPClient = &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return errRedirectRefused
		},
	}
	tr.Exchange = func(string) (string, error) { return "", io.ErrClosedPipe }
	_, err := tr.FetchJSON(testParams)
	if ae, ok := apierrors.As(err); !ok || ae.Code != "upstream_error" || !strings.Contains(ae.Message, "redirect") {
		t.Fatalf("err = %v, want upstream_error about the refused redirect", err)
	}
}

// TC-10a: HTTP 429 maps to rate_limited and is never retried.
func TestTC10aRateLimitedNoRetry(t *testing.T) {
	calls := 0
	tr := testTransport(roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		return cannedResponse(429, ``), nil
	}))
	tr.Exchange = func(string) (string, error) { return sentinelURL, nil }
	_, err := tr.FetchJSON(testParams)
	if ae, ok := apierrors.As(err); !ok || ae.Code != "rate_limited" {
		t.Fatalf("err = %v, want rate_limited", err)
	}
	if calls != 1 {
		t.Errorf("calls = %d, want 1 (no retry on 429)", calls)
	}
}

// TC-10b: HTTP 401 maps to credential_rejected.
func TestTC10bCredentialRejected(t *testing.T) {
	tr := testTransport(roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		return cannedResponse(401, ``), nil
	}))
	tr.Exchange = func(string) (string, error) { return sentinelURL, nil }
	_, err := tr.FetchJSON(testParams)
	if ae, ok := apierrors.As(err); !ok || ae.Code != "credential_rejected" {
		t.Fatalf("err = %v, want credential_rejected", err)
	}
}

// Network error text must never carry the request URL: the URL
// holds the credential parameter, and *url.Error embeds it. The
// transport unwraps it before formatting the failure.
func TestErrorTextNeverCarriesTheURL(t *testing.T) {
	tr := testTransport(roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		return nil, &url.Error{Op: "Get", URL: req.URL.String(), Err: io.ErrClosedPipe}
	}))
	tr.Exchange = func(string) (string, error) { return sentinelURL, nil }
	_, err := tr.FetchJSON(testParams)
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "hsurr") {
		t.Errorf("error text leaks the credential parameter: %v", err)
	}
}

// A 5xx is retried once (GET search is idempotent); the second
// attempt's success is the result.
func TestFiveHundredRetriedOnce(t *testing.T) {
	calls := 0
	tr := testTransport(roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return cannedResponse(500, ``), nil
		}
		return cannedResponse(200, `{"totalRecords": 1, "opportunitiesData": []}`), nil
	}))
	tr.Exchange = func(string) (string, error) { return sentinelURL, nil }
	result, err := tr.FetchJSON(testParams)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || result["totalRecords"].(float64) != 1 {
		t.Errorf("calls = %d, totalRecords = %v", calls, result["totalRecords"])
	}
}
