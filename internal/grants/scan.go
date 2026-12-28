package grants

// RunScan is the shared code path behind the grants-intel scan_new
// tool and CLI. It pulls the profile's keywords through search2,
// applies the profile's client-side agency and status guards, dedupes
// against the seen ledger, updates the ledger, and returns only new
// and updated opportunities.
//
// INTELLIGENCE ONLY: a scan reports opportunities for visibility and
// research. It never submits, starts, or prepares an application.

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/apierrors"
	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/digest"
	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/ledger"
	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/profile"
)

// DefaultLedgerPath is where grants scans keep the seen ledger,
// relative to the working directory.
const DefaultLedgerPath = "data/grants-ledger.jsonl"

// DefaultStatuses are the opportunity statuses a grants scan watches
// when the profile names none: open and forecasted. Closed and
// archived opportunities are history, not intelligence.
var DefaultStatuses = []string{"posted", "forecasted"}

// ScanResult is the scan_new output shape.
type ScanResult struct {
	Profile      string        `json:"profile"`
	RequestsUsed int           `json:"requestsUsed"`
	GuardDropped int           `json:"guardDropped"`
	TotalFetched int           `json:"totalFetched"`
	NewCount     int           `json:"newCount"`
	UpdatedCount int           `json:"updatedCount"`
	New          []Opportunity `json:"new"`
	Updated      []Opportunity `json:"updated"`
}

// ScanOptions drives RunScan.
type ScanOptions struct {
	LedgerPath string
	Today      string // ISO date; empty means today (tests pin it)
	Profile    *profile.Profile
	SearchURL  string // empty means DefaultSearchURL
}

// RunScan executes one grants scan.
func RunScan(poster Poster, opts ScanOptions) (*ScanResult, error) {
	prof := opts.Profile
	if prof == nil {
		prof = profile.Default
	}
	searchURL := opts.SearchURL
	if searchURL == "" {
		searchURL = DefaultSearchURL
	}
	today := opts.Today
	if today == "" {
		today = time.Now().Format("2006-01-02")
	}
	ledgerPath := opts.LedgerPath
	if ledgerPath == "" {
		ledgerPath = DefaultLedgerPath
	}

	statuses := prof.OppStatuses
	if len(statuses) == 0 {
		statuses = DefaultStatuses
	}
	filters := SearchFilters{
		Statuses:           statuses,
		Eligibilities:      prof.Eligibilities,
		Agencies:           prof.Agencies,
		FundingCategories:  prof.FundingCategories,
		FundingInstruments: prof.FundingInstruments,
	}
	// A scan requires keywords (spec 003, claim G-4): Grants.gov
	// search is keyword-driven, and a keyword-less scan would pull
	// the entire federal grants corpus — neither useful
	// intelligence nor polite use of a public API.
	keywords := prof.Keywords
	if len(keywords) == 0 {
		return nil, apierrors.New("invalid_profile",
			"grants scan requires a profile with at least one keyword")
	}

	fetched := map[string]Opportunity{}
	requestsUsed := 0
	guardDropped := 0
	for _, keyword := range keywords {
		result, err := SearchAll(poster, searchURL, keyword, filters)
		if err != nil {
			return nil, err
		}
		requestsUsed += result.RequestsUsed
		for _, opp := range result.Opportunities {
			// Client-side guards: the search is full-text and the
			// agency filter is only as good as the codes supplied,
			// so re-check what the hit itself carries.
			if !keepsAgency(prof, opp) || !keepsStatus(statuses, opp) {
				guardDropped++
				continue
			}
			fetched[opp.ID] = opp
		}
	}

	entries, err := ledger.Load(ledgerPath)
	if err != nil {
		return nil, err
	}
	var newOpps, updatedOpps []Opportunity
	for _, opp := range fetched {
		hash := ledger.RecordHash(opp.CanonicalJSON())
		state := ledger.Classify(entries, opp.ID, nil, hash)
		switch state {
		case ledger.New:
			newOpps = append(newOpps, opp)
		case ledger.Updated:
			updatedOpps = append(updatedOpps, opp)
		}
		if state != ledger.Unchanged {
			ledger.Apply(entries, opp.ID, opp.Title, opp.CloseDate, nil, hash, today)
		}
	}
	if len(newOpps) > 0 || len(updatedOpps) > 0 {
		if err := ledger.Save(ledgerPath, entries); err != nil {
			return nil, err
		}
	}
	sortOpps(newOpps)
	sortOpps(updatedOpps)
	if newOpps == nil {
		newOpps = []Opportunity{}
	}
	if updatedOpps == nil {
		updatedOpps = []Opportunity{}
	}
	return &ScanResult{
		Profile:      prof.Name,
		RequestsUsed: requestsUsed,
		GuardDropped: guardDropped,
		TotalFetched: len(fetched),
		NewCount:     len(newOpps),
		UpdatedCount: len(updatedOpps),
		New:          newOpps,
		Updated:      updatedOpps,
	}, nil
}

func keepsAgency(prof *profile.Profile, opp Opportunity) bool {
	if len(prof.Agencies) == 0 {
		return true
	}
	if opp.AgencyCode == nil {
		return false
	}
	for _, code := range prof.Agencies {
		if code == *opp.AgencyCode {
			return true
		}
	}
	return false
}

func keepsStatus(statuses []string, opp Opportunity) bool {
	if len(statuses) == 0 || opp.OppStatus == nil {
		return true
	}
	for _, s := range statuses {
		if strings.EqualFold(s, *opp.OppStatus) {
			return true
		}
	}
	return false
}

func sortOpps(opps []Opportunity) {
	sort.Slice(opps, func(i, j int) bool {
		di, dj := "9999", "9999"
		if opps[i].CloseDate != nil {
			di = *opps[i].CloseDate
		}
		if opps[j].CloseDate != nil {
			dj = *opps[j].CloseDate
		}
		if di != dj {
			return di < dj
		}
		return opps[i].Title < opps[j].Title
	})
}

func formatOpp(opp Opportunity) string {
	agency := opp.Agency
	if agency == "" {
		agency = "not listed"
	}
	closeDate := "no close date listed"
	if opp.CloseDate != nil {
		closeDate = *opp.CloseDate
	}
	status := "not listed"
	if opp.OppStatus != nil {
		status = *opp.OppStatus
	}
	return fmt.Sprintf("- %s\n  Agency: %s\n  Status: %s  |  Close date: %s\n  %s",
		opp.Title, agency, status, closeDate, opp.UILink)
}

// RenderDigest renders a grants scan result. The digest carries the
// intelligence-only standing note: this server reports opportunities
// for research; Axiovex does not apply.
func RenderDigest(result *ScanResult) string {
	header := fmt.Sprintf("Grants scan (profile: %s) | %d opportunities matched the profile | %d new, %d updated",
		result.Profile, result.TotalFetched, result.NewCount, result.UpdatedCount)
	blocks := func(opps []Opportunity) []string {
		out := make([]string, 0, len(opps))
		for _, o := range opps {
			out = append(out, formatOpp(o))
		}
		return out
	}
	note := "Grants intelligence only: this report is for visibility and research. It is not an application, and Axiovex Systems, LLC does not apply for grants through this tool.\n"
	return note + digest.Render(header, blocks(result.New), blocks(result.Updated))
}
