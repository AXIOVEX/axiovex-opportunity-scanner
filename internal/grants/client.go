// Package grants is the Grants.gov public API client plus the scan
// path behind the grants-intel MCP server and CLI.
//
// GRANTS INTELLIGENCE ONLY. This package searches federal grant
// opportunities for visibility and research. It never submits,
// starts, or prepares an application, and nothing in it presents
// Axiovex Systems, LLC as a grant applicant: Axiovex's SAM.gov
// registration carries a Financial Assistance Response of "No". See
// specs/003-grants-intelligence.
//
// The API is the public one the Grants.gov site itself uses:
// POST https://api.grants.gov/v1/api/search2 (and fetchOpportunity
// for one record). No authentication is required or used. Verified
// live on 2026-12-28: search2 returns
// {errorcode, msg, data: {hitCount, oppHits: [...]}} with hit dates
// as MM/DD/YYYY strings; fetchOpportunity's detail backend answered
// both verification calls with an "unavailable" payload, which
// GetOpportunity maps to upstream_error.
package grants

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/apierrors"
)

// DefaultSearchURL is the Grants.gov search2 endpoint.
const DefaultSearchURL = "https://api.grants.gov/v1/api/search2"

// DefaultFetchURL is the Grants.gov fetchOpportunity endpoint.
const DefaultFetchURL = "https://api.grants.gov/v1/api/fetchOpportunity"

// PageSize is the search2 page size scans page at.
const PageSize = 100

// Poster posts a JSON body to a URL and returns the decoded JSON
// object. Injected so tests drive this package with a mock.
type Poster interface {
	PostJSON(url string, body map[string]any) (map[string]any, error)
}

// HTTPPoster is the production Poster.
type HTTPPoster struct {
	Client    *http.Client
	SearchURL string
	FetchURL  string
}

// NewHTTPPoster builds the production poster.
func NewHTTPPoster() *HTTPPoster {
	return &HTTPPoster{
		Client:    &http.Client{Timeout: 60 * time.Second},
		SearchURL: DefaultSearchURL,
		FetchURL:  DefaultFetchURL,
	}
}

// PostJSON implements Poster.
func (p *HTTPPoster) PostJSON(url string, body map[string]any) (map[string]any, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return nil, apierrors.New("upstream_error", fmt.Sprintf("Grants.gov request failed: %v", err))
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := p.Client.Do(req)
	if err != nil {
		return nil, apierrors.New("upstream_error", fmt.Sprintf("Grants.gov request failed: %v", err))
	}
	defer resp.Body.Close()
	text, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, apierrors.New("upstream_error", fmt.Sprintf("Grants.gov request failed: %v", err))
	}
	if resp.StatusCode != 200 {
		return nil, apierrors.New("upstream_error", fmt.Sprintf("Grants.gov returned HTTP %d", resp.StatusCode))
	}
	var payload map[string]any
	if err := json.Unmarshal(text, &payload); err != nil {
		return nil, apierrors.New("bad_response", "Grants.gov response body was not valid JSON")
	}
	return payload, nil
}

// SearchBody builds one search2 request body. Filters join with "|",
// the API's multi-value separator; empty filters are omitted.
func SearchBody(keyword string, statuses, eligibilities, agencies, fundingCategories, fundingInstruments []string, rows, startRecordNum int) map[string]any {
	body := map[string]any{
		"rows":           rows,
		"startRecordNum": startRecordNum,
	}
	if keyword != "" {
		body["keyword"] = keyword
	}
	join := func(field string, values []string) {
		if len(values) > 0 {
			body[field] = strings.Join(values, "|")
		}
	}
	join("oppStatuses", statuses)
	join("eligibilities", eligibilities)
	join("agencies", agencies)
	join("fundingCategories", fundingCategories)
	join("fundingInstruments", fundingInstruments)
	return body
}

// Opportunity is the normalized grant opportunity shape.
type Opportunity struct {
	ID         string   `json:"id"`
	Number     *string  `json:"number"`
	Title      string   `json:"title"`
	AgencyCode *string  `json:"agencyCode"`
	Agency     string   `json:"agency"`
	OpenDate   *string  `json:"openDate"`
	CloseDate  *string  `json:"closeDate"`
	OppStatus  *string  `json:"oppStatus"`
	DocType    *string  `json:"docType"`
	ALNList    []string `json:"alnList"`
	UILink     string   `json:"uiLink"`
}

// CanonicalJSON is the opportunity's canonical form for ledger hashing.
func (o Opportunity) CanonicalJSON() []byte {
	data, _ := json.Marshal(o)
	return data
}

// apiDateToISO converts the API's MM/DD/YYYY dates to ISO. An empty
// value becomes nil; an unparseable one is carried through unchanged.
func apiDateToISO(value string) *string {
	if value == "" {
		return nil
	}
	if t, err := time.Parse("01/02/2006", value); err == nil {
		iso := t.Format("2006-01-02")
		return &iso
	}
	return &value
}

func strPtr(raw map[string]any, key string) *string {
	v, ok := raw[key]
	if !ok || v == nil {
		return nil
	}
	s, ok := v.(string)
	if !ok || s == "" {
		return nil
	}
	return &s
}

// NormalizeHit reduces one search2 hit to the normalized shape.
func NormalizeHit(raw map[string]any) Opportunity {
	id := ""
	if p := strPtr(raw, "id"); p != nil {
		id = *p
	}
	var aln []string
	if list, ok := raw["cfdaList"].([]any); ok {
		for _, item := range list {
			if s, ok := item.(string); ok {
				aln = append(aln, s)
			}
		}
	}
	if aln == nil {
		aln = []string{}
	}
	title := ""
	if p := strPtr(raw, "title"); p != nil {
		title = *p
	}
	agency := ""
	if p := strPtr(raw, "agency"); p != nil {
		agency = *p
	}
	return Opportunity{
		ID:         id,
		Number:     strPtr(raw, "number"),
		Title:      title,
		AgencyCode: strPtr(raw, "agencyCode"),
		Agency:     agency,
		OpenDate:   apiDateToISO(strVal(raw, "openDate")),
		CloseDate:  apiDateToISO(strVal(raw, "closeDate")),
		OppStatus:  strPtr(raw, "oppStatus"),
		DocType:    strPtr(raw, "docType"),
		ALNList:    aln,
		UILink:     "https://www.grants.gov/search-results-detail/" + id,
	}
}

func strVal(raw map[string]any, key string) string {
	if p := strPtr(raw, key); p != nil {
		return *p
	}
	return ""
}

// SearchFilters carries the server-side search2 filters.
type SearchFilters struct {
	Statuses           []string
	Eligibilities      []string
	Agencies           []string
	FundingCategories  []string
	FundingInstruments []string
}

// SearchResult is the outcome of a search.
type SearchResult struct {
	HitCount      int           `json:"hitCount"`
	Returned      int           `json:"returned"`
	RequestsUsed  int           `json:"requestsUsed"`
	Opportunities []Opportunity `json:"opportunities"`
}

func searchPage(poster Poster, searchURL, keyword string, filters SearchFilters, rows, start int) ([]Opportunity, int, error) {
	body := SearchBody(keyword, filters.Statuses, filters.Eligibilities,
		filters.Agencies, filters.FundingCategories, filters.FundingInstruments,
		rows, start)
	payload, err := poster.PostJSON(searchURL, body)
	if err != nil {
		return nil, 0, err
	}
	if code, ok := payload["errorcode"].(float64); ok && code != 0 {
		return nil, 0, apierrors.New("upstream_error",
			fmt.Sprintf("Grants.gov search failed: %v", payload["msg"]))
	}
	data, ok := payload["data"].(map[string]any)
	if !ok {
		return nil, 0, apierrors.New("bad_response", "Grants.gov response did not carry a data object")
	}
	hitCount := 0
	if hc, ok := data["hitCount"].(float64); ok {
		hitCount = int(hc)
	}
	var hits []Opportunity
	if list, ok := data["oppHits"].([]any); ok {
		for _, item := range list {
			if rec, ok := item.(map[string]any); ok {
				hits = append(hits, NormalizeHit(rec))
			}
		}
	}
	return hits, hitCount, nil
}

// Search runs one search page (rows records from startRecordNum).
func Search(poster Poster, searchURL, keyword string, filters SearchFilters, rows, startRecordNum int) (*SearchResult, error) {
	if rows < 1 {
		rows = 25
	}
	hits, hitCount, err := searchPage(poster, searchURL, keyword, filters, rows, startRecordNum)
	if err != nil {
		return nil, err
	}
	if hits == nil {
		hits = []Opportunity{}
	}
	return &SearchResult{
		HitCount:      hitCount,
		Returned:      len(hits),
		RequestsUsed:  1,
		Opportunities: hits,
	}, nil
}

// SearchAll pages through the full result set for one keyword,
// deduped by opportunity ID.
func SearchAll(poster Poster, searchURL, keyword string, filters SearchFilters) (*SearchResult, error) {
	collected := map[string]Opportunity{}
	var order []string
	requests := 0
	start := 0
	hitCount := 0
	for {
		hits, total, err := searchPage(poster, searchURL, keyword, filters, PageSize, start)
		if err != nil {
			return nil, err
		}
		hitCount = total
		requests++
		for _, hit := range hits {
			if hit.ID == "" {
				continue
			}
			if _, seen := collected[hit.ID]; !seen {
				order = append(order, hit.ID)
			}
			collected[hit.ID] = hit
		}
		start += len(hits)
		if len(hits) == 0 || start >= hitCount {
			break
		}
	}
	opps := make([]Opportunity, 0, len(order))
	for _, id := range order {
		opps = append(opps, collected[id])
	}
	return &SearchResult{
		HitCount:      hitCount,
		Returned:      len(opps),
		RequestsUsed:  requests,
		Opportunities: opps,
	}, nil
}

// GetOpportunity fetches one opportunity's detail through
// fetchOpportunity. The endpoint's detail backend was unavailable at
// verification time (2026-12-28) and answered with a message payload
// instead of a record; that shape maps to upstream_error. On success
// the API's data object is returned as received.
func GetOpportunity(poster Poster, fetchURL, id string) (map[string]any, error) {
	payload, err := poster.PostJSON(fetchURL, map[string]any{"id": id})
	if err != nil {
		return nil, err
	}
	if code, ok := payload["errorcode"].(float64); ok && code != 0 {
		return nil, apierrors.New("upstream_error",
			fmt.Sprintf("Grants.gov fetch failed: %v", payload["msg"]))
	}
	data, ok := payload["data"].(map[string]any)
	if !ok || len(data) == 0 {
		return nil, apierrors.New("not_found", fmt.Sprintf("no grant opportunity with ID %s", id))
	}
	if msg, ok := data["message"].(string); ok {
		if _, hasDetail := data["synopsis"]; !hasDetail {
			if _, hasID := data["id"]; !hasID {
				return nil, apierrors.New("upstream_error",
					"Grants.gov opportunity detail is unavailable upstream: "+msg)
			}
		}
	}
	return data, nil
}
