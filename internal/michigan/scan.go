package michigan

// RunScan is the shared code path behind the michigan-scanner
// scan_new tool and CLI. It asks the Source for the profile's
// keywords and commodity codes, applies the profile's client-side
// guards, dedupes against the seen ledger, updates the ledger, and
// returns only new and updated records. With the shipped SigmaSource
// a scan fails with route_unavailable (see the package finding); the
// path is exercised in tests with fixture sources.

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/digest"
	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/ledger"
	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/profile"
)

// DefaultLedgerPath is where Michigan scans keep the seen ledger,
// relative to the working directory.
const DefaultLedgerPath = "data/michigan-ledger.jsonl"

// ScanResult is the scan_new output shape.
type ScanResult struct {
	Profile      string   `json:"profile"`
	GuardDropped int      `json:"guardDropped"`
	TotalFetched int      `json:"totalFetched"`
	NewCount     int      `json:"newCount"`
	UpdatedCount int      `json:"updatedCount"`
	New          []Record `json:"new"`
	Updated      []Record `json:"updated"`
}

// ScanOptions drives RunScan.
type ScanOptions struct {
	LedgerPath string
	Today      string // ISO date; empty means today (tests pin it)
	Profile    *profile.Profile
}

// RunScan executes one Michigan scan against a Source.
func RunScan(ctx context.Context, source Source, opts ScanOptions) (*ScanResult, error) {
	prof := opts.Profile
	if prof == nil {
		prof = profile.Default
	}
	today := opts.Today
	if today == "" {
		today = time.Now().Format("2006-01-02")
	}
	ledgerPath := opts.LedgerPath
	if ledgerPath == "" {
		ledgerPath = DefaultLedgerPath
	}

	records, err := source.Search(ctx, Query{
		Keywords:       prof.Keywords,
		CommodityCodes: prof.CommodityCodes,
	})
	if err != nil {
		return nil, err
	}

	fetched := map[string]Record{}
	guardDropped := 0
	for _, record := range records {
		if record.ID == "" {
			continue
		}
		// Client-side guards: a source that returns more than the
		// profile asks for must not flood the digest or the ledger.
		if !keepsCommodity(prof, record) || !keepsKeyword(prof, record) {
			guardDropped++
			continue
		}
		fetched[record.ID] = record
	}

	entries, err := ledger.Load(ledgerPath)
	if err != nil {
		return nil, err
	}
	var newRecords, updatedRecords []Record
	for _, record := range fetched {
		hash := ledger.RecordHash(record.CanonicalJSON())
		state := ledger.Classify(entries, record.ID, nil, hash)
		switch state {
		case ledger.New:
			newRecords = append(newRecords, record)
		case ledger.Updated:
			updatedRecords = append(updatedRecords, record)
		}
		if state != ledger.Unchanged {
			ledger.Apply(entries, record.ID, record.Title,
				record.ResponseDeadLine, nil, hash, today)
		}
	}
	if len(newRecords) > 0 || len(updatedRecords) > 0 {
		if err := ledger.Save(ledgerPath, entries); err != nil {
			return nil, err
		}
	}
	sortRecords(newRecords)
	sortRecords(updatedRecords)
	if newRecords == nil {
		newRecords = []Record{}
	}
	if updatedRecords == nil {
		updatedRecords = []Record{}
	}
	return &ScanResult{
		Profile:      prof.Name,
		GuardDropped: guardDropped,
		TotalFetched: len(fetched),
		NewCount:     len(newRecords),
		UpdatedCount: len(updatedRecords),
		New:          newRecords,
		Updated:      updatedRecords,
	}, nil
}

func keepsCommodity(prof *profile.Profile, record Record) bool {
	if len(prof.CommodityCodes) == 0 {
		return true
	}
	for _, code := range record.CommodityCodes {
		for _, want := range prof.CommodityCodes {
			if code == want {
				return true
			}
		}
	}
	return false
}

func keepsKeyword(prof *profile.Profile, record Record) bool {
	if len(prof.Keywords) == 0 {
		return true
	}
	haystack := strings.ToLower(record.Title + " " + record.Description)
	for _, keyword := range prof.Keywords {
		if strings.Contains(haystack, strings.ToLower(keyword)) {
			return true
		}
	}
	return false
}

func sortRecords(records []Record) {
	sort.Slice(records, func(i, j int) bool {
		di, dj := "9999", "9999"
		if records[i].ResponseDeadLine != nil {
			di = *records[i].ResponseDeadLine
		}
		if records[j].ResponseDeadLine != nil {
			dj = *records[j].ResponseDeadLine
		}
		if di != dj {
			return di < dj
		}
		return records[i].Title < records[j].Title
	})
}

func formatRecord(record Record) string {
	buyer := record.Buyer
	if buyer == "" {
		buyer = "not listed"
	}
	deadline := "no deadline listed"
	if record.ResponseDeadLine != nil {
		deadline = *record.ResponseDeadLine
	}
	commodity := "not listed"
	if len(record.CommodityCodes) > 0 {
		commodity = strings.Join(record.CommodityCodes, ", ")
	}
	status := record.Status
	if status == "" {
		status = "not listed"
	}
	return fmt.Sprintf("- %s\n  Buyer: %s\n  Commodity codes: %s  |  Status: %s  |  Response deadline: %s\n  %s",
		record.Title, buyer, commodity, status, deadline, record.UILink)
}

// RenderDigest renders a Michigan scan result in the shared digest
// shape.
func RenderDigest(result *ScanResult) string {
	header := fmt.Sprintf("Michigan scan (profile: %s) | %d solicitations matched the profile | %d new, %d updated",
		result.Profile, result.TotalFetched, result.NewCount, result.UpdatedCount)
	blocks := func(records []Record) []string {
		out := make([]string, 0, len(records))
		for _, r := range records {
			out = append(out, formatRecord(r))
		}
		return out
	}
	return digest.Render(header, blocks(result.New), blocks(result.Updated))
}
