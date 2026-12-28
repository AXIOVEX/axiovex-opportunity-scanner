// Package samgov is the SAM.gov Get Opportunities API v2 client plus
// the scan path behind the samgov-scanner MCP server and CLI.
//
// The client is pure request building, pagination, and response
// normalization. The actual HTTP fetch is injected as a FetchFunc so
// tests drive this package with a mock and production passes the
// transport's FetchJSON. This package never sees the API key: the
// transport adds it to the request URL (connector credential exchange
// when available, otherwise the SAM_GOV_API_KEY environment variable).
package samgov

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/apierrors"
)

// APIPath is the Get Opportunities v2 search endpoint path.
const APIPath = "/opportunities/v2/search"

// MaxLimit is the API's per-request record cap.
const MaxLimit = 1000

// MaxWindowDays is the widest posted window the API accepts.
const MaxWindowDays = 366

// FetchFunc fetches one API request (parameter map) and returns the
// decoded JSON object.
type FetchFunc func(params map[string]string) (map[string]any, error)

var isoDateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func parseISODate(value, field string) (time.Time, error) {
	if !isoDateRe.MatchString(value) {
		return time.Time{}, apierrors.New("invalid_window",
			fmt.Sprintf("%s must be an ISO date (YYYY-MM-DD), got %q", field, value))
	}
	t, err := time.Parse("2006-01-02", value)
	if err != nil {
		return time.Time{}, apierrors.New("invalid_window",
			fmt.Sprintf("%s must be an ISO date (YYYY-MM-DD), got %q", field, value))
	}
	return t, nil
}

// ValidateWindow checks a posted window: ordered, and at most one year
// wide. It runs before any API call.
func ValidateWindow(postedFrom, postedTo string) error {
	start, err := parseISODate(postedFrom, "posted_from")
	if err != nil {
		return err
	}
	end, err := parseISODate(postedTo, "posted_to")
	if err != nil {
		return err
	}
	if end.Before(start) {
		return apierrors.New("invalid_window",
			fmt.Sprintf("posted_to %s is before posted_from %s", postedTo, postedFrom))
	}
	if int(end.Sub(start).Hours()/24) > MaxWindowDays {
		return apierrors.New("invalid_window",
			"posted window is wider than one year, which the SAM.gov API rejects")
	}
	return nil
}

// APIDate formats a date the way the SAM.gov API requires: MM/DD/YYYY.
func APIDate(t time.Time) string { return t.Format("01/02/2006") }

func clampLimit(limit *int) int {
	if limit == nil {
		return 100
	}
	if *limit < 1 {
		return 1
	}
	if *limit > MaxLimit {
		return MaxLimit
	}
	return *limit
}

// SearchOptions carries the optional filters for BuildParams, Search,
// and SearchAllPages. Empty strings and nil slices mean "not set".
type SearchOptions struct {
	NAICSCode   string
	PSCCode     string
	SetAside    string
	NoticeTypes []string
	Keyword     string
	State       string
	Limit       *int
	Offset      int
}

// BuildParams builds one API request parameter map. It validates the
// window first.
//
// The v2 API's documented filter names are ncode (NAICS) and ccode
// (PSC/classification). It silently ignores naicsCode / pscCode, which
// is how the first live scan of the Python build came back unfiltered
// (spec 001, second amendment, 2026-12-28).
func BuildParams(postedFrom, postedTo string, opts SearchOptions) (map[string]string, error) {
	if err := ValidateWindow(postedFrom, postedTo); err != nil {
		return nil, err
	}
	start, _ := parseISODate(postedFrom, "posted_from")
	end, _ := parseISODate(postedTo, "posted_to")
	params := map[string]string{
		"postedFrom": APIDate(start),
		"postedTo":   APIDate(end),
		"limit":      fmt.Sprint(clampLimit(opts.Limit)),
		"offset":     fmt.Sprint(opts.Offset),
	}
	if opts.NAICSCode != "" {
		params["ncode"] = opts.NAICSCode
	}
	if opts.PSCCode != "" {
		params["ccode"] = opts.PSCCode
	}
	if opts.SetAside != "" {
		params["typeOfSetAside"] = opts.SetAside
	}
	if len(opts.NoticeTypes) > 0 {
		params["ptype"] = strings.Join(opts.NoticeTypes, ",")
	}
	if opts.Keyword != "" {
		params["title"] = opts.Keyword
	}
	if opts.State != "" {
		params["state"] = opts.State
	}
	return params, nil
}

var smallWords = map[string]bool{"of": true, "the": true, "and": true, "for": true}

// titleSegment title-cases one all-caps path segment for display:
// small words stay lowercase (except as the first word) and short
// all-caps acronyms (US, DOD) are preserved.
func titleSegment(segment string) string {
	words := strings.Fields(segment)
	for i, word := range words {
		lower := strings.ToLower(word)
		switch {
		case i > 0 && smallWords[lower]:
			words[i] = lower
		case isAllCapsAlpha(word) && len([]rune(word)) <= 3:
			words[i] = word
		default:
			words[i] = capitalize(word)
		}
	}
	return strings.Join(words, " ")
}

func isAllCapsAlpha(word string) bool {
	hasLetter := false
	for _, r := range word {
		if r >= 'a' && r <= 'z' {
			return false
		}
		if r >= 'A' && r <= 'Z' {
			hasLetter = true
		}
	}
	return hasLetter
}

func capitalize(word string) string {
	lower := strings.ToLower(word)
	runes := []rune(lower)
	if len(runes) == 0 {
		return word
	}
	runes[0] = []rune(strings.ToUpper(string(runes[0])))[0]
	return string(runes)
}

// DeriveAgency builds the agency display name for a record.
//
// Search records carry no organizationName; the hierarchy is the
// dot-separated fullParentPathName (DEPT OF DEFENSE.DEPT OF THE
// NAVY.NAVSUP...). The agency is its first two segments, title-cased:
// "Dept of Defense / Dept of the Navy". Falls back to the department /
// sub-tier join when the path is absent.
func DeriveAgency(raw map[string]any) string {
	path := strVal(raw, "fullParentPathName")
	var segments []string
	for _, part := range strings.Split(path, ".") {
		if part = strings.TrimSpace(part); part != "" {
			segments = append(segments, part)
		}
	}
	if len(segments) > 0 {
		if len(segments) > 2 {
			segments = segments[:2]
		}
		titled := make([]string, len(segments))
		for i, s := range segments {
			titled[i] = titleSegment(s)
		}
		return strings.Join(titled, " / ")
	}
	var parts []string
	for _, key := range []string{"department", "subTier"} {
		if v := strVal(raw, key); v != "" {
			parts = append(parts, v)
		}
	}
	return strings.Join(parts, " / ")
}

// Notice is the spec's normalized notice shape.
type Notice struct {
	NoticeID           *string  `json:"noticeId"`
	Title              string   `json:"title"`
	SolicitationNumber *string  `json:"solicitationNumber"`
	Agency             string   `json:"agency"`
	Type               *string  `json:"type"`
	TypeOfSetAside     *string  `json:"typeOfSetAside"`
	NAICSCode          *string  `json:"naicsCode"`
	NAICSCodes         []string `json:"naicsCodes"`
	PSCCode            *string  `json:"pscCode"`
	PostedDate         *string  `json:"postedDate"`
	UpdatedDate        *string  `json:"updatedDate"`
	ResponseDeadLine   *string  `json:"responseDeadLine"`
	State              *string  `json:"state"`
	Active             *bool    `json:"active"`
	UILink             string   `json:"uiLink"`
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

func strVal(raw map[string]any, key string) string {
	if p := strPtr(raw, key); p != nil {
		return *p
	}
	return ""
}

// NormalizeNotice reduces one API record to the normalized notice shape.
func NormalizeNotice(raw map[string]any) Notice {
	var codes []string
	if list, ok := raw["naicsCodes"].([]any); ok {
		for _, item := range list {
			if s, ok := item.(string); ok {
				codes = append(codes, s)
			}
		}
	}
	if len(codes) == 0 {
		if c := strPtr(raw, "naicsCode"); c != nil {
			codes = []string{*c}
		} else {
			codes = []string{}
		}
	}
	var active *bool
	if b, ok := raw["active"].(bool); ok {
		active = &b
	}
	return Notice{
		NoticeID:           strPtr(raw, "noticeId"),
		Title:              strVal(raw, "title"),
		SolicitationNumber: strPtr(raw, "solicitationNumber"),
		Agency:             DeriveAgency(raw),
		Type:               strPtr(raw, "type"),
		TypeOfSetAside:     strPtr(raw, "typeOfSetAside"),
		NAICSCode:          strPtr(raw, "naicsCode"),
		NAICSCodes:         codes,
		PSCCode:            strPtr(raw, "classificationCode"),
		PostedDate:         strPtr(raw, "postedDate"),
		UpdatedDate:        strPtr(raw, "updatedDate"),
		ResponseDeadLine:   strPtr(raw, "responseDeadLine"),
		State:              strPtr(raw, "state"),
		Active:             active,
		UILink:             strVal(raw, "uiLink"),
	}
}

// CanonicalJSON is the notice's canonical form for ledger hashing.
func (n Notice) CanonicalJSON() []byte {
	data, _ := json.Marshal(n)
	return data
}

func fetchPage(fetch FetchFunc, params map[string]string) ([]map[string]any, int, error) {
	payload, err := fetch(params)
	if err != nil {
		return nil, 0, err
	}
	rawRecords, ok := payload["opportunitiesData"]
	if !ok {
		return nil, 0, apierrors.New("bad_response",
			"SAM.gov response did not carry an opportunitiesData list")
	}
	var records []map[string]any
	if list, ok := rawRecords.([]any); ok {
		for _, item := range list {
			if rec, ok := item.(map[string]any); ok {
				records = append(records, rec)
			}
		}
	}
	total := len(records)
	if t, ok := payload["totalRecords"].(float64); ok {
		total = int(t)
	}
	return records, total, nil
}

// SearchResult is the outcome of one logical search or scan pull.
type SearchResult struct {
	TotalRecords int      `json:"totalRecords"`
	Returned     int      `json:"returned"`
	RequestsUsed int      `json:"requestsUsed"`
	Notices      []Notice `json:"notices"`
}

// Search runs one logical search. Several NAICS codes mean one request
// per code, merged and deduped by noticeId. No pagination beyond the
// caller's page.
func Search(fetch FetchFunc, postedFrom, postedTo string, opts SearchOptions, naicsCodes []string) (*SearchResult, error) {
	codes := naicsCodes
	if len(codes) == 0 {
		codes = []string{""}
	}
	merged := map[string]Notice{}
	var order []string
	totalRecords := 0
	requests := 0
	for _, code := range codes {
		per := opts
		per.NAICSCode = code
		params, err := BuildParams(postedFrom, postedTo, per)
		if err != nil {
			return nil, err
		}
		records, total, err := fetchPage(fetch, params)
		if err != nil {
			return nil, err
		}
		requests++
		totalRecords += total
		for _, raw := range records {
			notice := NormalizeNotice(raw)
			if notice.NoticeID == nil {
				continue
			}
			if _, seen := merged[*notice.NoticeID]; !seen {
				order = append(order, *notice.NoticeID)
			}
			merged[*notice.NoticeID] = notice
		}
	}
	notices := make([]Notice, 0, len(order))
	for _, id := range order {
		notices = append(notices, merged[id])
	}
	return &SearchResult{
		TotalRecords: totalRecords,
		Returned:     len(notices),
		RequestsUsed: requests,
		Notices:      notices,
	}, nil
}

// SearchAllPages fetches every page for a single NAICS code (or none).
// Used by scans, where missing a notice is worse than one extra
// request.
func SearchAllPages(fetch FetchFunc, postedFrom, postedTo string, opts SearchOptions) (*SearchResult, error) {
	pageSize := clampLimit(opts.Limit)
	collected := map[string]Notice{}
	var order []string
	requests := 0
	offset := 0
	total := 0
	for {
		per := opts
		limit := pageSize
		per.Limit = &limit
		per.Offset = offset
		params, err := BuildParams(postedFrom, postedTo, per)
		if err != nil {
			return nil, err
		}
		records, pageTotal, err := fetchPage(fetch, params)
		if err != nil {
			return nil, err
		}
		total = pageTotal
		requests++
		for _, raw := range records {
			notice := NormalizeNotice(raw)
			if notice.NoticeID == nil {
				continue
			}
			if _, seen := collected[*notice.NoticeID]; !seen {
				order = append(order, *notice.NoticeID)
			}
			collected[*notice.NoticeID] = notice
		}
		offset += len(records)
		if len(records) == 0 || offset >= total {
			break
		}
	}
	notices := make([]Notice, 0, len(order))
	for _, id := range order {
		notices = append(notices, collected[id])
	}
	return &SearchResult{
		TotalRecords: total,
		Returned:     len(notices),
		RequestsUsed: requests,
		Notices:      notices,
	}, nil
}

// GetOpportunity fetches one notice by noticeId over a one-year window
// ending today.
func GetOpportunity(fetch FetchFunc, noticeID string) (Notice, error) {
	today := time.Now()
	start := today.AddDate(0, 0, -365)
	params := map[string]string{
		"noticeid":   noticeID,
		"postedFrom": APIDate(start),
		"postedTo":   APIDate(today),
		"limit":      "1",
		"offset":     "0",
	}
	payload, err := fetch(params)
	if err != nil {
		return Notice{}, err
	}
	records, _ := payload["opportunitiesData"].([]any)
	if len(records) == 0 {
		return Notice{}, apierrors.New("not_found",
			fmt.Sprintf("no notice with ID %s in the last year", noticeID))
	}
	rec, _ := records[0].(map[string]any)
	return NormalizeNotice(rec), nil
}
