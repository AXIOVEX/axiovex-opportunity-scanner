package samgov

import (
	"testing"

	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/apierrors"
)

func rawNotice(id string, overrides map[string]any) map[string]any {
	raw := map[string]any{
		"noticeId":           id,
		"title":              "Notice " + id,
		"solicitationNumber": "SOL-1",
		"department":         "DEPT OF TEST",
		"subTier":            "Test Agency",
		"fullParentPathName": "DEPT OF TEST.Test Agency.Division of Examples",
		"postedDate":         "2026-12-20T00:00:00Z",
		"type":               "Solicitation",
		"typeOfSetAside":     "SBA",
		"naicsCode":          "541611",
		"classificationCode": "R410",
		"active":             true,
		"responseDeadLine":   "2027-01-15T17:00:00Z",
		"uiLink":             "https://sam.gov/opp/" + id,
	}
	for k, v := range overrides {
		if v == nil {
			delete(raw, k)
		} else {
			raw[k] = v
		}
	}
	return raw
}

func payload(records []map[string]any, total *int) map[string]any {
	list := make([]any, len(records))
	for i, r := range records {
		list[i] = r
	}
	t := len(records)
	if total != nil {
		t = *total
	}
	return map[string]any{
		"totalRecords":      float64(t),
		"limit":             float64(1000),
		"offset":            float64(0),
		"opportunitiesData": list,
	}
}

type recordingFetch struct {
	calls   []map[string]string
	handler func(params map[string]string) map[string]any
}

func (f *recordingFetch) fetch(params map[string]string) (map[string]any, error) {
	cp := make(map[string]string, len(params))
	for k, v := range params {
		cp[k] = v
	}
	f.calls = append(f.calls, cp)
	return f.handler(params), nil
}

func intPtr(i int) *int { return &i }

// TC-1a: ISO dates convert to MM/DD/YYYY.
func TestTC1aISODateConversion(t *testing.T) {
	params, err := BuildParams("2026-12-01", "2026-12-28", SearchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if params["postedFrom"] != "12/01/2026" || params["postedTo"] != "12/28/2026" {
		t.Errorf("params = %v", params)
	}
}

// TC-1b: a reversed range is rejected before any call.
func TestTC1bReversedRangeRejected(t *testing.T) {
	rf := &recordingFetch{handler: func(map[string]string) map[string]any { return payload(nil, nil) }}
	_, err := Search(rf.fetch, "2026-12-28", "2026-12-01", SearchOptions{}, nil)
	if ae, ok := apierrors.As(err); !ok || ae.Code != "invalid_window" {
		t.Fatalf("err = %v, want invalid_window", err)
	}
	if len(rf.calls) != 0 {
		t.Errorf("calls = %d, want 0 (rejected before any call)", len(rf.calls))
	}
}

// TC-1c: a span over one year is rejected.
func TestTC1cOverOneYearRejected(t *testing.T) {
	err := ValidateWindow("2025-01-01", "2026-12-31")
	if ae, ok := apierrors.As(err); !ok || ae.Code != "invalid_window" {
		t.Fatalf("err = %v, want invalid_window", err)
	}
}

// TC-2a: the full filter set maps to the documented wire names.
func TestTC2aFullFilterSet(t *testing.T) {
	params, err := BuildParams("2026-12-01", "2026-12-28", SearchOptions{
		NAICSCode:   "541611",
		PSCCode:     "R410",
		SetAside:    "SBA",
		NoticeTypes: []string{"o", "k"},
		Keyword:     "training",
		State:       "MI",
		Limit:       intPtr(50),
		Offset:      5,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"postedFrom": "12/01/2026", "postedTo": "12/28/2026",
		"limit": "50", "offset": "5",
		"ncode": "541611", "ccode": "R410", "typeOfSetAside": "SBA",
		"ptype": "o,k", "title": "training", "state": "MI",
	}
	if len(params) != len(want) {
		t.Fatalf("params = %v, want %v", params, want)
	}
	for k, v := range want {
		if params[k] != v {
			t.Errorf("params[%q] = %q, want %q", k, params[k], v)
		}
	}
}

// TC-2b: minimal inputs produce only the required parameters.
func TestTC2bMinimalParams(t *testing.T) {
	params, err := BuildParams("2026-12-01", "2026-12-28", SearchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(params) != 4 {
		t.Errorf("params = %v, want only postedFrom/postedTo/limit/offset", params)
	}
}

// TC-2c: limit clamps to 1..1000, default 100.
func TestTC2cLimitClamped(t *testing.T) {
	params, _ := BuildParams("2026-12-01", "2026-12-02", SearchOptions{Limit: intPtr(5000)})
	if params["limit"] != "1000" {
		t.Errorf("limit = %s, want 1000", params["limit"])
	}
	params, _ = BuildParams("2026-12-01", "2026-12-02", SearchOptions{Limit: intPtr(0)})
	if params["limit"] != "1" {
		t.Errorf("limit = %s, want 1", params["limit"])
	}
	params, _ = BuildParams("2026-12-01", "2026-12-02", SearchOptions{})
	if params["limit"] != "100" {
		t.Errorf("limit = %s, want default 100", params["limit"])
	}
}

// TC-5: pagination reads the full result set.
func TestTC5Pagination(t *testing.T) {
	three := 3
	pages := map[string]map[string]any{
		"0": payload([]map[string]any{rawNotice("A", nil), rawNotice("B", nil)}, &three),
		"2": payload([]map[string]any{rawNotice("C", nil)}, &three),
	}
	rf := &recordingFetch{handler: func(p map[string]string) map[string]any { return pages[p["offset"]] }}
	result, err := SearchAllPages(rf.fetch, "2026-12-01", "2026-12-28", SearchOptions{
		NAICSCode: "541611", Limit: intPtr(2),
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Returned != 3 || result.RequestsUsed != 2 {
		t.Errorf("returned = %d, requests = %d; want 3 and 2", result.Returned, result.RequestsUsed)
	}
	if len(rf.calls) != 2 || rf.calls[0]["offset"] != "0" || rf.calls[1]["offset"] != "2" {
		t.Errorf("offsets = %v", rf.calls)
	}
}

// TC-6: multi-NAICS search merges and dedupes.
func TestTC6MultiNAICSMerge(t *testing.T) {
	byCode := map[string][]map[string]any{
		"541611": {rawNotice("A", nil), rawNotice("B", nil)},
		"541512": {rawNotice("B", nil), rawNotice("C", nil)},
	}
	rf := &recordingFetch{handler: func(p map[string]string) map[string]any {
		return payload(byCode[p["ncode"]], nil)
	}}
	result, err := Search(rf.fetch, "2026-12-01", "2026-12-28", SearchOptions{}, []string{"541611", "541512"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Returned != 3 || result.RequestsUsed != 2 {
		t.Errorf("returned = %d, requests = %d; want 3 and 2", result.Returned, result.RequestsUsed)
	}
	ids := map[string]bool{}
	for _, n := range result.Notices {
		ids[*n.NoticeID] = true
	}
	for _, want := range []string{"A", "B", "C"} {
		if !ids[want] {
			t.Errorf("notice %s missing", want)
		}
	}
}

// TC-13c: agency derivation from fullParentPathName, plus fallback.
func TestTC13cAgencyDerivation(t *testing.T) {
	notice := NormalizeNotice(rawNotice("A", nil))
	if notice.Agency != "Dept of Test / Test Agency" {
		t.Errorf("agency = %q", notice.Agency)
	}
	if len(notice.NAICSCodes) != 1 || notice.NAICSCodes[0] != "541611" {
		t.Errorf("naicsCodes = %v", notice.NAICSCodes)
	}
	dhs := NormalizeNotice(rawNotice("B", map[string]any{
		"fullParentPathName": "HOMELAND SECURITY, DEPARTMENT OF.US CUSTOMS AND BORDER PROTECTION.OFFICE OF ACQUISITION",
	}))
	if dhs.Agency != "Homeland Security, Department of / US Customs and Border Protection" {
		t.Errorf("agency = %q", dhs.Agency)
	}
	fallback := NormalizeNotice(rawNotice("C", map[string]any{"fullParentPathName": nil}))
	if fallback.Agency != "DEPT OF TEST / Test Agency" {
		t.Errorf("fallback agency = %q", fallback.Agency)
	}
}
