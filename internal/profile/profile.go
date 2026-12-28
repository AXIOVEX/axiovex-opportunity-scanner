// Package profile holds the filter profile shared by all three
// scanners in this repo. A scan is driven by a profile: the codes,
// keywords, and gates that decide what a source pull keeps. Profiles
// are configuration, not code. Load one from a JSON file with Load, or
// use Default, which applies no filters at all.
//
// Profile JSON schema (every field optional; unknown fields are
// rejected):
//
//		{
//		  "name": "my-profile",
//		  "keywords": ["management consulting"],
//		  "naics_codes": ["541611", "541512"],
//		  "psc_codes": ["R410"],
//		  "commodity_codes": ["961-00"],
//		  "kept_set_asides": ["SBA", null],
//		  "notice_types": ["o", "k", "r", "p"],
//		  "agencies": ["DOD"],
//		  "eligibilities": ["25"],
//		  "funding_categories": ["T"],
//		  "funding_instruments": ["G"],
//		  "opp_statuses": ["posted", "forecasted"]
//		}
//
//	  - name: free-text label, used in the scan digest header.
//	  - keywords: search terms. Grants scans issue one search per keyword;
//	    Michigan scans match them against titles and descriptions.
//	  - naics_codes: SAM.gov NAICS codes. A SAM scan makes one API pull per
//	    code. Empty means a single pull with no NAICS filter.
//	  - psc_codes: SAM.gov PSC codes of interest, carried for search and
//	    reporting; a SAM scan keys on NAICS (the API takes one PSC per
//	    request), so callers filter on pscCode client-side when needed.
//	  - commodity_codes: Michigan NIGP commodity codes of interest.
//	  - kept_set_asides: SAM.gov typeOfSetAside codes to keep. The JSON
//	    null entry means unrestricted notices (no set-aside on the
//	    notice). Omit the field to keep every set-aside.
//	  - notice_types: SAM.gov API ptype codes (o solicitation, k combined
//	    synopsis/solicitation, r sources sought, p presolicitation).
//	    Empty means no type filter.
//	  - agencies, eligibilities, funding_categories, funding_instruments,
//	    opp_statuses: Grants.gov search filters (agency codes, applicant
//	    eligibility codes, funding category and instrument codes, and
//	    opportunity statuses), sent server-side and, where the search hit
//	    carries the field, re-checked client-side.
//
// Scans also apply the profile client-side (KeepsNAICS, KeepsType,
// KeepsSetAside): an upstream API silently ignores a filter parameter
// it does not recognize, so a scan never trusts that the server
// filtered. See claim C-13 in specs/001-opportunity-scanner.
package profile

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/apierrors"
)

// NoticeTypeDisplay maps SAM.gov ptype codes to the display strings the
// API reports on each record. The scan's client-side type guard checks
// against it (spec 001, C-13).
var NoticeTypeDisplay = map[string]string{
	"o": "Solicitation",
	"k": "Combined Synopsis/Solicitation",
	"r": "Sources Sought",
	"p": "Presolicitation",
}

// Profile is one validated filter profile.
type Profile struct {
	Name               string
	Keywords           []string
	NAICSCodes         []string
	PSCCodes           []string
	CommodityCodes     []string
	KeptSetAsides      *SetAsideSet // nil: keep every set-aside
	NoticeTypes        []string
	Agencies           []string
	Eligibilities      []string
	FundingCategories  []string
	FundingInstruments []string
	OppStatuses        []string
}

// SetAsideSet is the set of typeOfSetAside codes a profile keeps. A nil
// entry in Codes stands for an unrestricted notice (the API reports no
// set-aside, or an empty one, for those).
type SetAsideSet struct {
	Codes map[string]bool // key "" stands for unrestricted
}

// KeepsSetAside reports whether a notice with the given set-aside code
// (empty string for unrestricted) passes the profile's gate.
func (p *Profile) KeepsSetAside(code string) bool {
	if p.KeptSetAsides == nil {
		return true
	}
	return p.KeptSetAsides.Codes[code]
}

// KeepsNAICS is the client-side NAICS guard (C-13): true when the
// profile names no NAICS codes, or the notice's codes intersect the
// profile's set. It exists because the API silently ignores a filter
// it does not recognize; a scan must not trust that the server
// filtered.
func (p *Profile) KeepsNAICS(codes []string) bool {
	if len(p.NAICSCodes) == 0 {
		return true
	}
	want := make(map[string]bool, len(p.NAICSCodes))
	for _, c := range p.NAICSCodes {
		want[c] = true
	}
	for _, c := range codes {
		if want[c] {
			return true
		}
	}
	return false
}

// KeepsType is the client-side notice-type guard (C-13): true when the
// profile names no notice types, or the notice's display type is one
// of the display names the profile's ptype codes map to. Matching is
// case-insensitive with whitespace collapsed.
func (p *Profile) KeepsType(displayType string) bool {
	if len(p.NoticeTypes) == 0 {
		return true
	}
	got := displayKey(displayType)
	for _, code := range p.NoticeTypes {
		if display, ok := NoticeTypeDisplay[code]; ok && displayKey(display) == got {
			return true
		}
	}
	return false
}

func displayKey(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(value), " "))
}

// Default applies no filters: the profile used when the caller
// configures nothing.
var Default = &Profile{Name: "default"}

var profileKeys = map[string]bool{
	"name": true, "keywords": true, "naics_codes": true,
	"psc_codes": true, "commodity_codes": true, "kept_set_asides": true,
	"notice_types": true, "agencies": true, "eligibilities": true,
	"funding_categories": true, "funding_instruments": true,
	"opp_statuses": true,
}

func invalidf(format string, args ...any) *apierrors.Error {
	return apierrors.New("invalid_profile", fmt.Sprintf(format, args...))
}

func stringList(raw json.RawMessage, field string) ([]string, error) {
	if string(raw) == "null" {
		return nil, nil
	}
	var items []string
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, invalidf("profile field %s must be a list of strings", field)
	}
	for _, item := range items {
		if item == "" {
			return nil, invalidf("profile field %s must be a list of strings", field)
		}
	}
	return items, nil
}

// FromMap validates a decoded profile object and builds a Profile.
func FromMap(data map[string]json.RawMessage) (*Profile, error) {
	for key := range data {
		if !profileKeys[key] {
			return nil, invalidf("unknown profile field: %s", key)
		}
	}
	p := &Profile{Name: "default"}
	if raw, ok := data["name"]; ok {
		var name string
		if err := json.Unmarshal(raw, &name); err != nil || name == "" {
			return nil, invalidf("profile field name must be a string")
		}
		p.Name = name
	}
	lists := []struct {
		field string
		dst   *[]string
	}{
		{"keywords", &p.Keywords},
		{"naics_codes", &p.NAICSCodes},
		{"psc_codes", &p.PSCCodes},
		{"commodity_codes", &p.CommodityCodes},
		{"notice_types", &p.NoticeTypes},
		{"agencies", &p.Agencies},
		{"eligibilities", &p.Eligibilities},
		{"funding_categories", &p.FundingCategories},
		{"funding_instruments", &p.FundingInstruments},
		{"opp_statuses", &p.OppStatuses},
	}
	for _, l := range lists {
		if raw, ok := data[l.field]; ok {
			items, err := stringList(raw, l.field)
			if err != nil {
				return nil, err
			}
			*l.dst = items
		}
	}
	if raw, ok := data["kept_set_asides"]; ok && string(raw) != "null" {
		var entries []*string
		if err := json.Unmarshal(raw, &entries); err != nil {
			return nil, invalidf("profile field kept_set_asides must be a list of strings and/or null")
		}
		set := &SetAsideSet{Codes: map[string]bool{}}
		for _, entry := range entries {
			code := ""
			if entry != nil {
				code = *entry
			}
			set.Codes[code] = true
		}
		p.KeptSetAsides = set
	}
	return p, nil
}

// Parse validates profile JSON held in memory.
func Parse(data []byte) (*Profile, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, invalidf("profile is not valid JSON: %v", err)
	}
	if raw == nil {
		return nil, invalidf("profile must be a JSON object")
	}
	return FromMap(raw)
}

// Load reads and validates a filter profile from a JSON file.
func Load(path string) (*Profile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, invalidf("profile file not found: %s", path)
		}
		return nil, invalidf("profile file could not be read: %v", err)
	}
	p, err := Parse(data)
	if err != nil {
		if ae, ok := apierrors.As(err); ok && strings.Contains(ae.Message, "not valid JSON") {
			return nil, ae
		}
		return nil, err
	}
	return p, nil
}
