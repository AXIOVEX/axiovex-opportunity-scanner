package michigan

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/apierrors"
	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/profile"
)

func strptr(s string) *string { return &s }

// fixtureSource is a lawful test double: canned records behind the
// Source interface, standing in for a future public feed.
type fixtureSource struct {
	records []Record
}

func (f fixtureSource) Search(_ context.Context, _ Query) ([]Record, error) {
	return f.records, nil
}

func (f fixtureSource) Fetch(_ context.Context, id string) (Record, error) {
	for _, r := range f.records {
		if r.ID == id {
			return r, nil
		}
	}
	return Record{}, apierrors.New("not_found", "no Michigan solicitation with ID "+id)
}

var fixtureRecords = []Record{
	{
		ID: "MI-1", Title: "Management Consulting Services", Buyer: "DTMB",
		Status: "Open", PostedDate: strptr("2026-12-20"),
		ResponseDeadLine: strptr("2027-01-20"),
		CommodityCodes:   []string{"961-00"},
		UILink:           "https://sigma.michigan.gov/example/MI-1",
		Description:      "Organizational consulting for state agencies",
	},
	{
		ID: "MI-2", Title: "Road Salt Supply", Buyer: "MDOT",
		Status: "Open", PostedDate: strptr("2026-12-21"),
		ResponseDeadLine: strptr("2027-01-10"),
		CommodityCodes:   []string{"750-00"},
		UILink:           "https://sigma.michigan.gov/example/MI-2",
		Description:      "Bulk road salt",
	},
}

// Scan over a fixture source: the keyword guard drops off-profile
// records, and the ledger dedupes a repeat scan.
func TestScanWithFixtureSource(t *testing.T) {
	ledgerPath := filepath.Join(t.TempDir(), "michigan.jsonl")
	prof := &profile.Profile{Name: "test-mi", Keywords: []string{"consulting"}}
	source := fixtureSource{records: fixtureRecords}
	result, err := RunScan(context.Background(), source, ScanOptions{
		LedgerPath: ledgerPath, Today: "2026-12-28", Profile: prof,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.NewCount != 1 || result.GuardDropped != 1 {
		t.Fatalf("new = %d, guardDropped = %d; want 1 and 1", result.NewCount, result.GuardDropped)
	}
	if result.New[0].ID != "MI-1" {
		t.Errorf("new = %+v", result.New)
	}
	result2, err := RunScan(context.Background(), source, ScanOptions{
		LedgerPath: ledgerPath, Today: "2026-12-29", Profile: prof,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result2.NewCount != 0 || result2.UpdatedCount != 0 {
		t.Errorf("repeat scan new = %d, updated = %d; want 0 and 0", result2.NewCount, result2.UpdatedCount)
	}
}

// The commodity-code guard keeps only records carrying a profile code.
func TestCommodityGuard(t *testing.T) {
	ledgerPath := filepath.Join(t.TempDir(), "michigan.jsonl")
	prof := &profile.Profile{Name: "test-mi", CommodityCodes: []string{"750-00"}}
	source := fixtureSource{records: fixtureRecords}
	result, err := RunScan(context.Background(), source, ScanOptions{
		LedgerPath: ledgerPath, Today: "2026-12-28", Profile: prof,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.NewCount != 1 || result.New[0].ID != "MI-2" {
		t.Errorf("new = %+v", result.New)
	}
}

// The shipped SIGMA source returns route_unavailable, and a scan
// surfaces it unchanged (spec 002 finding).
func TestSigmaSourceRouteUnavailable(t *testing.T) {
	source := SigmaSource{}
	_, err := source.Search(context.Background(), Query{})
	if ae, ok := apierrors.As(err); !ok || ae.Code != "route_unavailable" {
		t.Fatalf("search err = %v, want route_unavailable", err)
	}
	_, err = RunScan(context.Background(), source, ScanOptions{
		LedgerPath: filepath.Join(t.TempDir(), "michigan.jsonl"),
		Today:      "2026-12-28",
	})
	if ae, ok := apierrors.As(err); !ok || ae.Code != "route_unavailable" {
		t.Fatalf("scan err = %v, want route_unavailable", err)
	}
}
