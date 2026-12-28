package grants

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/apierrors"
	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/ledger"
	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/profile"
)

type fakePoster struct {
	bodies  []map[string]any
	handler func(url string, body map[string]any) (map[string]any, error)
}

func (f *fakePoster) PostJSON(url string, body map[string]any) (map[string]any, error) {
	f.bodies = append(f.bodies, body)
	return f.handler(url, body)
}

func rawHit(id, title, agencyCode, agency, status string) map[string]any {
	return map[string]any{
		"id": id, "number": "OPP-" + id, "title": title,
		"agencyCode": agencyCode, "agency": agency,
		"openDate": "12/01/2026", "closeDate": "02/15/2027",
		"oppStatus": status, "docType": "synopsis",
		"cfdaList": []any{"93.000"},
	}
}

func searchPayload(hits []map[string]any, hitCount int) map[string]any {
	list := make([]any, len(hits))
	for i, h := range hits {
		list[i] = h
	}
	return map[string]any{
		"errorcode": float64(0),
		"msg":       "Webservice Succeeds",
		"data": map[string]any{
			"hitCount": float64(hitCount),
			"oppHits":  list,
		},
	}
}

// TC-G2a: the search body joins multi-value filters with | and omits empty
// filters (the API's documented shape).
func TestSearchBodyShape(t *testing.T) {
	body := SearchBody("workforce", []string{"posted", "forecasted"},
		[]string{"25"}, nil, nil, nil, 100, 0)
	if body["oppStatuses"] != "posted|forecasted" {
		t.Errorf("oppStatuses = %v", body["oppStatuses"])
	}
	if body["eligibilities"] != "25" {
		t.Errorf("eligibilities = %v", body["eligibilities"])
	}
	if _, present := body["agencies"]; present {
		t.Error("empty agencies filter must be omitted")
	}
	if body["keyword"] != "workforce" || body["rows"] != 100 {
		t.Errorf("body = %v", body)
	}
}

// TC-G2b: hits normalize: MM/DD/YYYY dates become ISO, the ALN list carries
// over, and the detail link is the Grants.gov record page.
func TestNormalizeHit(t *testing.T) {
	opp := NormalizeHit(rawHit("123", "Workforce Training", "NSF", "National Science Foundation", "posted"))
	if opp.OpenDate == nil || *opp.OpenDate != "2026-12-01" {
		t.Errorf("openDate = %v", opp.OpenDate)
	}
	if opp.CloseDate == nil || *opp.CloseDate != "2027-02-15" {
		t.Errorf("closeDate = %v", opp.CloseDate)
	}
	if len(opp.ALNList) != 1 || opp.ALNList[0] != "93.000" {
		t.Errorf("alnList = %v", opp.ALNList)
	}
	if opp.UILink != "https://www.grants.gov/search-results-detail/123" {
		t.Errorf("uiLink = %s", opp.UILink)
	}
	forecast := NormalizeHit(map[string]any{"id": "9", "title": "F", "closeDate": ""})
	if forecast.CloseDate != nil {
		t.Errorf("empty closeDate = %v, want nil", forecast.CloseDate)
	}
}

// TC-G2c: SearchAll pages on startRecordNum until hitCount is read.
func TestSearchAllPagination(t *testing.T) {
	poster := &fakePoster{handler: func(_ string, body map[string]any) (map[string]any, error) {
		switch body["startRecordNum"] {
		case 0:
			return searchPayload([]map[string]any{
				rawHit("1", "One", "NSF", "NSF", "posted"),
				rawHit("2", "Two", "NSF", "NSF", "posted"),
			}, 3), nil
		default:
			return searchPayload([]map[string]any{
				rawHit("3", "Three", "NSF", "NSF", "posted"),
			}, 3), nil
		}
	}}
	result, err := SearchAll(poster, DefaultSearchURL, "workforce", SearchFilters{Statuses: []string{"posted"}})
	if err != nil {
		t.Fatal(err)
	}
	if result.Returned != 3 || result.RequestsUsed != 2 {
		t.Errorf("returned = %d, requests = %d; want 3 and 2", result.Returned, result.RequestsUsed)
	}
}

// TC-G2d: a nonzero API errorcode maps to upstream_error.
func TestSearchErrorCode(t *testing.T) {
	poster := &fakePoster{handler: func(_ string, _ map[string]any) (map[string]any, error) {
		return map[string]any{"errorcode": float64(1), "msg": "bad request"}, nil
	}}
	_, err := Search(poster, DefaultSearchURL, "x", SearchFilters{}, 25, 0)
	if ae, ok := apierrors.As(err); !ok || ae.Code != "upstream_error" {
		t.Fatalf("err = %v, want upstream_error", err)
	}
}

// TC-G3: the agency guard drops off-profile hits, the ledger dedupes
// a repeat scan, and a changed record comes back as updated.
func TestScanGuardsLedgerAndUpdate(t *testing.T) {
	ledgerPath := filepath.Join(t.TempDir(), "grants.jsonl")
	prof := &profile.Profile{
		Name:     "test-grants",
		Keywords: []string{"workforce"},
		Agencies: []string{"NSF"},
	}
	poster := &fakePoster{handler: func(_ string, _ map[string]any) (map[string]any, error) {
		return searchPayload([]map[string]any{
			rawHit("1", "Workforce One", "NSF", "National Science Foundation", "posted"),
			rawHit("2", "Workforce Two", "USDA", "Dept of Agriculture", "posted"),
		}, 2), nil
	}}
	result, err := RunScan(poster, ScanOptions{LedgerPath: ledgerPath, Today: "2026-12-28", Profile: prof})
	if err != nil {
		t.Fatal(err)
	}
	if result.NewCount != 1 || result.GuardDropped != 1 {
		t.Fatalf("new = %d, guardDropped = %d; want 1 and 1", result.NewCount, result.GuardDropped)
	}
	if result.New[0].ID != "1" {
		t.Errorf("new = %+v", result.New)
	}
	// Repeat scan: nothing new.
	result2, err := RunScan(poster, ScanOptions{LedgerPath: ledgerPath, Today: "2026-12-29", Profile: prof})
	if err != nil {
		t.Fatal(err)
	}
	if result2.NewCount != 0 || result2.UpdatedCount != 0 {
		t.Errorf("repeat scan new = %d, updated = %d; want 0 and 0", result2.NewCount, result2.UpdatedCount)
	}
	// Changed close date: updated.
	poster.handler = func(_ string, _ map[string]any) (map[string]any, error) {
		hit := rawHit("1", "Workforce One", "NSF", "National Science Foundation", "posted")
		hit["closeDate"] = "03/01/2027"
		return searchPayload([]map[string]any{hit}, 1), nil
	}
	result3, err := RunScan(poster, ScanOptions{LedgerPath: ledgerPath, Today: "2026-12-30", Profile: prof})
	if err != nil {
		t.Fatal(err)
	}
	if result3.UpdatedCount != 1 {
		t.Errorf("updated = %d, want 1", result3.UpdatedCount)
	}
	entries, _ := ledger.Load(ledgerPath)
	if entries["1"].FirstSeen != "2026-12-28" {
		t.Errorf("firstSeen = %s, want preserved", entries["1"].FirstSeen)
	}
}

// TC-G5a/G5b/G5c: GetOpportunity: the upstream "detail unavailable" payload shape
// maps to upstream_error; a detail payload returns as received.
func TestGetOpportunity(t *testing.T) {
	unavailable := &fakePoster{handler: func(_ string, _ map[string]any) (map[string]any, error) {
		return map[string]any{
			"errorcode": float64(0),
			"data": map[string]any{
				"serverURI": "https://apply07.grants.gov/grantsws/rest/opportunity/details",
				"message":   "No response received, as the webservice at the backend server is not available.",
			},
		}, nil
	}}
	_, err := GetOpportunity(unavailable, DefaultFetchURL, "361169")
	if ae, ok := apierrors.As(err); !ok || ae.Code != "upstream_error" {
		t.Fatalf("err = %v, want upstream_error", err)
	}
	okPoster := &fakePoster{handler: func(_ string, _ map[string]any) (map[string]any, error) {
		return map[string]any{
			"errorcode": float64(0),
			"data":      map[string]any{"id": float64(361169), "synopsis": map[string]any{"agency": "HHS"}},
		}, nil
	}}
	data, err := GetOpportunity(okPoster, DefaultFetchURL, "361169")
	if err != nil {
		t.Fatal(err)
	}
	if _, present := data["synopsis"]; !present {
		t.Errorf("data = %v", data)
	}
}

// TC-G4: a keyword-less profile is rejected with invalid_profile
// before any request is made.
func TestScanRequiresKeywords(t *testing.T) {
	poster := &fakePoster{handler: func(_ string, _ map[string]any) (map[string]any, error) {
		return searchPayload(nil, 0), nil
	}}
	_, err := RunScan(poster, ScanOptions{
		LedgerPath: filepath.Join(t.TempDir(), "g.jsonl"), Today: "2026-12-28",
		Profile: &profile.Profile{Name: "empty"}})
	if err == nil {
		t.Fatal("keyword-less scan succeeded, want invalid_profile")
	}
	if ae, ok := apierrors.As(err); !ok || ae.Code != "invalid_profile" {
		t.Errorf("error = %v, want invalid_profile", err)
	}
	if len(poster.bodies) != 0 {
		t.Errorf("poster called %d times, want 0", len(poster.bodies))
	}
}

// TC-G1a: the digest carries the intelligence-only standing note.
func TestDigestCarriesIntelligenceNote(t *testing.T) {
	result := &ScanResult{Profile: "test", New: []Opportunity{}, Updated: []Opportunity{}}
	text := RenderDigest(result)
	if !strings.Contains(text, "Grants intelligence only") {
		t.Errorf("digest lacks the intelligence-only note:\n%s", text)
	}
	if !strings.Contains(text, "No new or updated notices.") {
		t.Errorf("digest lacks the empty line:\n%s", text)
	}
}
