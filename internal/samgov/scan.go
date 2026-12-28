package samgov

// RunScan is the shared code path behind the MCP scan_new tool and
// the CLI. It pulls a filter profile for a posted window, applies the
// profile's client-side NAICS and notice-type guards (C-13) and its
// set-aside gate, dedupes against the seen ledger, updates the
// ledger, and returns only new and updated notices. With no profile,
// the default profile applies no filters.

import (
	"fmt"
	"sort"
	"time"

	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/digest"
	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/ledger"
	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/profile"
)

// DefaultLedgerPath is where scans keep the seen ledger, relative to
// the working directory. Run the CLI or server from the repo root, or
// override with --ledger / SAMGOV_SCANNER_LEDGER.
const DefaultLedgerPath = "data/seen-ledger.jsonl"

// ScanResult is the scan_new output shape.
type ScanResult struct {
	Profile      string   `json:"profile"`
	Window       Window   `json:"window"`
	RequestsUsed int      `json:"requestsUsed"`
	GuardDropped int      `json:"guardDropped"`
	TotalFetched int      `json:"totalFetched"`
	NewCount     int      `json:"newCount"`
	UpdatedCount int      `json:"updatedCount"`
	New          []Notice `json:"new"`
	Updated      []Notice `json:"updated"`
}

// Window is the scanned posted window, as ISO dates.
type Window struct {
	PostedFrom string `json:"postedFrom"`
	PostedTo   string `json:"postedTo"`
}

// DefaultWindow returns the window of the last `days` days ending
// today, as ISO dates.
func DefaultWindow(days int) (string, string) {
	today := time.Now()
	start := today.AddDate(0, 0, -days)
	return start.Format("2006-01-02"), today.Format("2006-01-02")
}

// ScanOptions drives RunScan.
type ScanOptions struct {
	PostedFrom string // ISO date; empty fills from Days
	PostedTo   string // ISO date; empty fills from Days
	Days       int
	LedgerPath string
	Today      string // ISO date; empty means today (tests pin it)
	Profile    *profile.Profile
}

// RunScan executes one scan.
func RunScan(fetch FetchFunc, opts ScanOptions) (*ScanResult, error) {
	prof := opts.Profile
	if prof == nil {
		prof = profile.Default
	}
	postedFrom, postedTo := opts.PostedFrom, opts.PostedTo
	if postedFrom == "" || postedTo == "" {
		dFrom, dTo := DefaultWindow(opts.Days)
		if postedFrom == "" {
			postedFrom = dFrom
		}
		if postedTo == "" {
			postedTo = dTo
		}
	}
	// Validate once up front so a bad window fails before any request.
	if err := ValidateWindow(postedFrom, postedTo); err != nil {
		return nil, err
	}
	today := opts.Today
	if today == "" {
		today = time.Now().Format("2006-01-02")
	}
	ledgerPath := opts.LedgerPath
	if ledgerPath == "" {
		ledgerPath = DefaultLedgerPath
	}

	// One wide pull per NAICS code in the profile, or a single
	// unfiltered pull when the profile names no codes.
	codes := prof.NAICSCodes
	if len(codes) == 0 {
		codes = []string{""}
	}
	fetched := map[string]Notice{}
	requestsUsed := 0
	guardDropped := 0
	for _, code := range codes {
		result, err := SearchAllPages(fetch, postedFrom, postedTo, SearchOptions{
			NAICSCode:   code,
			NoticeTypes: prof.NoticeTypes,
		})
		if err != nil {
			return nil, err
		}
		requestsUsed += result.RequestsUsed
		for _, notice := range result.Notices {
			// Client-side guards first (C-13): the API silently
			// ignores a filter it does not recognize, so an
			// off-profile record must never reach the set-aside
			// gate or the ledger.
			if !prof.KeepsNAICS(notice.NAICSCodes) || !prof.KeepsType(strVal2(notice.Type)) {
				guardDropped++
				continue
			}
			setAside := ""
			if notice.TypeOfSetAside != nil {
				setAside = *notice.TypeOfSetAside
			}
			if !prof.KeepsSetAside(setAside) {
				continue
			}
			fetched[*notice.NoticeID] = notice
		}
	}

	entries, err := ledger.Load(ledgerPath)
	if err != nil {
		return nil, err
	}
	var newNotices, updatedNotices []Notice
	for _, notice := range fetched {
		lastUpdated := notice.UpdatedDate
		if lastUpdated == nil {
			lastUpdated = notice.PostedDate
		}
		hash := ledger.RecordHash(notice.CanonicalJSON())
		state := ledger.Classify(entries, *notice.NoticeID, lastUpdated, hash)
		switch state {
		case ledger.New:
			newNotices = append(newNotices, notice)
		case ledger.Updated:
			updatedNotices = append(updatedNotices, notice)
		}
		if state != ledger.Unchanged {
			ledger.Apply(entries, *notice.NoticeID, notice.Title,
				notice.ResponseDeadLine, lastUpdated, hash, today)
		}
	}
	if len(newNotices) > 0 || len(updatedNotices) > 0 {
		if err := ledger.Save(ledgerPath, entries); err != nil {
			return nil, err
		}
	}

	sortNotices(newNotices)
	sortNotices(updatedNotices)
	if newNotices == nil {
		newNotices = []Notice{}
	}
	if updatedNotices == nil {
		updatedNotices = []Notice{}
	}
	return &ScanResult{
		Profile:      prof.Name,
		Window:       Window{PostedFrom: postedFrom, PostedTo: postedTo},
		RequestsUsed: requestsUsed,
		GuardDropped: guardDropped,
		TotalFetched: len(fetched),
		NewCount:     len(newNotices),
		UpdatedCount: len(updatedNotices),
		New:          newNotices,
		Updated:      updatedNotices,
	}, nil
}

func sortNotices(notices []Notice) {
	sort.Slice(notices, func(i, j int) bool {
		di, dj := "9999", "9999"
		if notices[i].ResponseDeadLine != nil {
			di = *notices[i].ResponseDeadLine
		}
		if notices[j].ResponseDeadLine != nil {
			dj = *notices[j].ResponseDeadLine
		}
		if di != dj {
			return di < dj
		}
		return notices[i].Title < notices[j].Title
	})
}

func strVal2(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func formatNotice(notice Notice) string {
	setAside := "unrestricted"
	if notice.TypeOfSetAside != nil {
		setAside = *notice.TypeOfSetAside
	}
	deadline := "no deadline listed"
	if notice.ResponseDeadLine != nil {
		deadline = *notice.ResponseDeadLine
	}
	title := notice.Title
	if title == "" {
		title = "(untitled notice)"
	}
	agency := notice.Agency
	if agency == "" {
		agency = "not listed"
	}
	naics := "not listed"
	if notice.NAICSCode != nil {
		naics = *notice.NAICSCode
	}
	return fmt.Sprintf("- %s\n  Agency: %s\n  NAICS: %s  |  Set-aside: %s  |  Response deadline: %s\n  %s",
		title, agency, naics, setAside, deadline, notice.UILink)
}

// RenderDigest renders a scan result in the spec's CLI digest shape.
func RenderDigest(result *ScanResult) string {
	header := fmt.Sprintf("Opportunity scan (profile: %s) | posted %s to %s | %d notices matched the profile | %d new, %d updated",
		result.Profile, result.Window.PostedFrom, result.Window.PostedTo,
		result.TotalFetched, result.NewCount, result.UpdatedCount)
	blocks := func(notices []Notice) []string {
		out := make([]string, 0, len(notices))
		for _, n := range notices {
			out = append(out, formatNotice(n))
		}
		return out
	}
	return digest.Render(header, blocks(result.New), blocks(result.Updated))
}
