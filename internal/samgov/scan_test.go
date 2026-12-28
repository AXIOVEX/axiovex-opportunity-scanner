package samgov

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/ledger"
	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/profile"
)

var testProfile = &profile.Profile{
	Name:          "test",
	NAICSCodes:    []string{"541611"},
	PSCCodes:      []string{"R410"},
	KeptSetAsides: &profile.SetAsideSet{Codes: map[string]bool{"SBA": true, "": true}},
	NoticeTypes:   []string{"o", "k", "r", "p"},
}

func scanFetch(recordsByCode map[string][]map[string]any) *recordingFetch {
	return &recordingFetch{handler: func(p map[string]string) map[string]any {
		return payload(recordsByCode[p["ncode"]], nil)
	}}
}

func runScan(t *testing.T, fetch FetchFunc, ledgerPath string, prof *profile.Profile) *ScanResult {
	t.Helper()
	result, err := RunScan(fetch, ScanOptions{
		PostedFrom: "2026-12-21",
		PostedTo:   "2026-12-28",
		LedgerPath: ledgerPath,
		Today:      "2026-12-28",
		Profile:    prof,
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// TC-7a: a first scan reports everything as new and ledgers it.
func TestTC7aFirstScanAllNew(t *testing.T) {
	ledgerPath := filepath.Join(t.TempDir(), "seen.jsonl")
	fetch := scanFetch(map[string][]map[string]any{
		"541611": {rawNotice("A", nil), rawNotice("B", nil)},
	})
	result := runScan(t, fetch.fetch, ledgerPath, testProfile)
	if result.NewCount != 2 || result.UpdatedCount != 0 {
		t.Errorf("new = %d, updated = %d; want 2 and 0", result.NewCount, result.UpdatedCount)
	}
	entries, err := ledger.Load(ledgerPath)
	if err != nil {
		t.Fatal(err)
	}
	if entries["A"].FirstSeen != "2026-12-28" {
		t.Errorf("firstSeen = %s, want 2026-12-28", entries["A"].FirstSeen)
	}
}

// TC-7b: a repeat scan of unchanged records reports nothing.
func TestTC7bRepeatScanEmpty(t *testing.T) {
	ledgerPath := filepath.Join(t.TempDir(), "seen.jsonl")
	fetch := scanFetch(map[string][]map[string]any{"541611": {rawNotice("A", nil)}})
	runScan(t, fetch.fetch, ledgerPath, testProfile)
	fetch2 := scanFetch(map[string][]map[string]any{"541611": {rawNotice("A", nil)}})
	result := runScan(t, fetch2.fetch, ledgerPath, testProfile)
	if result.NewCount != 0 || result.UpdatedCount != 0 {
		t.Errorf("new = %d, updated = %d; want 0 and 0", result.NewCount, result.UpdatedCount)
	}
}

// TC-8a: an advanced updatedDate reports the notice as updated and
// preserves firstSeen.
func TestTC8aUpdatedDateAdvance(t *testing.T) {
	ledgerPath := filepath.Join(t.TempDir(), "seen.jsonl")
	fetch := scanFetch(map[string][]map[string]any{
		"541611": {rawNotice("A", map[string]any{"updatedDate": "2026-12-21T00:00:00Z"})},
	})
	runScan(t, fetch.fetch, ledgerPath, testProfile)
	fetch2 := scanFetch(map[string][]map[string]any{
		"541611": {rawNotice("A", map[string]any{"updatedDate": "2026-12-27T00:00:00Z"})},
	})
	result := runScan(t, fetch2.fetch, ledgerPath, testProfile)
	if result.UpdatedCount != 1 || *result.Updated[0].NoticeID != "A" {
		t.Fatalf("updated = %+v", result.Updated)
	}
	entries, _ := ledger.Load(ledgerPath)
	if entries["A"].FirstSeen != "2026-12-28" {
		t.Errorf("firstSeen = %s, want preserved 2026-12-28", entries["A"].FirstSeen)
	}
	if entries["A"].LastUpdated == nil || *entries["A"].LastUpdated != "2026-12-27T00:00:00Z" {
		t.Errorf("lastUpdated = %v", entries["A"].LastUpdated)
	}
}

// TC-8b: a hash-only change (title) reports the notice as updated.
func TestTC8bHashOnlyChange(t *testing.T) {
	ledgerPath := filepath.Join(t.TempDir(), "seen.jsonl")
	fetch := scanFetch(map[string][]map[string]any{"541611": {rawNotice("A", nil)}})
	runScan(t, fetch.fetch, ledgerPath, testProfile)
	fetch2 := scanFetch(map[string][]map[string]any{
		"541611": {rawNotice("A", map[string]any{"title": "Revised title"})},
	})
	result := runScan(t, fetch2.fetch, ledgerPath, testProfile)
	if result.UpdatedCount != 1 || *result.Updated[0].NoticeID != "A" {
		t.Errorf("updated = %+v", result.Updated)
	}
}

// TC-9: the profile's set-aside gate drops non-kept codes, and every
// request carries the profile's ptype set and no set-aside parameter.
func TestTC9SetAsideGateAndNoticeTypes(t *testing.T) {
	ledgerPath := filepath.Join(t.TempDir(), "seen.jsonl")
	records := []map[string]any{
		rawNotice("KEEP-SBA", nil),
		rawNotice("KEEP-OPEN", map[string]any{"typeOfSetAside": nil}),
		rawNotice("DROP-8A", map[string]any{"typeOfSetAside": "8A"}),
	}
	fetch := scanFetch(map[string][]map[string]any{"541611": records})
	result := runScan(t, fetch.fetch, ledgerPath, testProfile)
	ids := map[string]bool{}
	for _, n := range result.New {
		ids[*n.NoticeID] = true
	}
	if !ids["KEEP-SBA"] || !ids["KEEP-OPEN"] || ids["DROP-8A"] {
		t.Errorf("new ids = %v", ids)
	}
	if len(fetch.calls) == 0 {
		t.Fatal("no calls recorded")
	}
	for _, call := range fetch.calls {
		if call["ptype"] != "o,k,r,p" {
			t.Errorf("ptype = %q, want o,k,r,p", call["ptype"])
		}
		if _, present := call["typeOfSetAside"]; present {
			t.Error("scan must not send a set-aside parameter")
		}
	}
}

// TC-12d: with no profile configured, a scan makes one unfiltered
// pull and keeps every set-aside.
func TestTC12dDefaultProfileUnfiltered(t *testing.T) {
	ledgerPath := filepath.Join(t.TempDir(), "seen.jsonl")
	fetch := scanFetch(map[string][]map[string]any{
		"": {rawNotice("ANY", map[string]any{"typeOfSetAside": "8A"})},
	})
	result := runScan(t, fetch.fetch, ledgerPath, nil)
	if result.Profile != "default" {
		t.Errorf("profile = %q, want default", result.Profile)
	}
	if result.NewCount != 1 || *result.New[0].NoticeID != "ANY" {
		t.Errorf("new = %+v", result.New)
	}
	if len(fetch.calls) != 1 {
		t.Fatalf("calls = %d, want 1", len(fetch.calls))
	}
	if _, present := fetch.calls[0]["ncode"]; present {
		t.Error("default scan must not send ncode")
	}
	if _, present := fetch.calls[0]["ptype"]; present {
		t.Error("default scan must not send ptype")
	}
}

// TC-13a: a mixed-NAICS pull is guarded client-side, including the
// naicsCodes list route, and off-profile records never reach the
// ledger.
func TestTC13aMixedNAICSGuarded(t *testing.T) {
	ledgerPath := filepath.Join(t.TempDir(), "seen.jsonl")
	records := []map[string]any{
		rawNotice("ON-CODE", nil),
		rawNotice("OFF-CODE", map[string]any{"naicsCode": "332919", "naicsCodes": []any{"332919"}}),
		rawNotice("LIST-CODE", map[string]any{"naicsCode": nil, "naicsCodes": []any{"541611"}}),
	}
	fetch := scanFetch(map[string][]map[string]any{"541611": records})
	result := runScan(t, fetch.fetch, ledgerPath, testProfile)
	ids := map[string]bool{}
	for _, n := range result.New {
		ids[*n.NoticeID] = true
	}
	if !ids["ON-CODE"] || !ids["LIST-CODE"] || ids["OFF-CODE"] {
		t.Errorf("new ids = %v", ids)
	}
	if result.GuardDropped != 1 {
		t.Errorf("guardDropped = %d, want 1", result.GuardDropped)
	}
	entries, _ := ledger.Load(ledgerPath)
	if _, present := entries["OFF-CODE"]; present {
		t.Error("off-profile record reached the ledger")
	}
}

// TC-13b: off-profile display types are dropped; matching is
// case-insensitive.
func TestTC13bOffProfileTypesDropped(t *testing.T) {
	ledgerPath := filepath.Join(t.TempDir(), "seen.jsonl")
	records := []map[string]any{
		rawNotice("SOL", map[string]any{"type": "Solicitation"}),
		rawNotice("SS", map[string]any{"type": "sources sought"}),
		rawNotice("AWARD", map[string]any{"type": "Award Notice"}),
		rawNotice("JUST", map[string]any{"type": "Justification"}),
	}
	fetch := scanFetch(map[string][]map[string]any{"541611": records})
	result := runScan(t, fetch.fetch, ledgerPath, testProfile)
	ids := map[string]bool{}
	for _, n := range result.New {
		ids[*n.NoticeID] = true
	}
	if !ids["SOL"] || !ids["SS"] || ids["AWARD"] || ids["JUST"] {
		t.Errorf("new ids = %v", ids)
	}
	if result.GuardDropped != 2 {
		t.Errorf("guardDropped = %d, want 2", result.GuardDropped)
	}
}

// TC-11: the CLI digest carries title, agency, NAICS, deadline, and
// link for a notice, and the empty-scan line for an empty result.
func TestTC11DigestShape(t *testing.T) {
	notice := NormalizeNotice(rawNotice("A", nil))
	result := &ScanResult{
		Profile:      "test",
		Window:       Window{PostedFrom: "2026-12-21", PostedTo: "2026-12-28"},
		RequestsUsed: 9,
		TotalFetched: 1,
		NewCount:     1,
		New:          []Notice{notice},
		Updated:      []Notice{},
	}
	text := RenderDigest(result)
	for _, want := range []string{"Notice A", "Dept of Test / Test Agency", "541611", "2027-01-15", "https://sam.gov/opp/A"} {
		if !strings.Contains(text, want) {
			t.Errorf("digest missing %q:\n%s", want, text)
		}
	}
	empty := &ScanResult{
		Profile: "test",
		Window:  Window{PostedFrom: "2026-12-21", PostedTo: "2026-12-28"},
		New:     []Notice{},
		Updated: []Notice{},
	}
	if !strings.Contains(RenderDigest(empty), "No new or updated notices.") {
		t.Error("empty digest must carry the no-new-notices line")
	}
}
