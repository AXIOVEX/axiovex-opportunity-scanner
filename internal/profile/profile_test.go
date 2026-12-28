package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/apierrors"
)

// TC-12a: the shipped Axiovex example profile loads with its fields
// intact (spec 001, C-12).
func TestTC12aAxiovexExampleProfile(t *testing.T) {
	path := filepath.Join("..", "..", "examples", "axiovex-profile.json")
	p, err := Load(path)
	if err != nil {
		t.Fatalf("load example profile: %v", err)
	}
	if p.Name != "axiovex" {
		t.Errorf("name = %q, want axiovex", p.Name)
	}
	if len(p.NAICSCodes) != 9 {
		t.Errorf("naics codes = %d, want 9", len(p.NAICSCodes))
	}
	found := false
	for _, c := range p.NAICSCodes {
		if c == "541611" {
			found = true
		}
	}
	if !found {
		t.Error("541611 missing from naics codes")
	}
	if len(p.PSCCodes) != 9 {
		t.Errorf("psc codes = %d, want 9", len(p.PSCCodes))
	}
	if p.KeptSetAsides == nil || !p.KeptSetAsides.Codes["SBA"] || !p.KeptSetAsides.Codes[""] {
		t.Errorf("kept set-asides = %+v, want {SBA, unrestricted}", p.KeptSetAsides)
	}
	if len(p.NoticeTypes) != 4 {
		t.Errorf("notice types = %v, want o,k,r,p", p.NoticeTypes)
	}
}

// TC-12b: the default profile keeps everything.
func TestTC12bDefaultProfileKeepsEverything(t *testing.T) {
	p := Default
	if len(p.NAICSCodes) != 0 {
		t.Errorf("default naics = %v, want empty", p.NAICSCodes)
	}
	if p.KeptSetAsides != nil {
		t.Errorf("default kept set-asides = %+v, want nil", p.KeptSetAsides)
	}
	if !p.KeepsSetAside("8A") || !p.KeepsSetAside("") {
		t.Error("default profile must keep every set-aside")
	}
	if !p.KeepsNAICS([]string{"999999"}) || !p.KeepsType("Award Notice") {
		t.Error("default profile guards must pass everything")
	}
}

// TC-12c: invalid profiles are rejected with invalid_profile.
func TestTC12cInvalidProfilesRejected(t *testing.T) {
	for _, data := range []string{
		`{"bogus_field": 1}`,
		`{"kept_set_asides": "SBA"}`,
		`{"naics_codes": "541611"}`,
		`{"naics_codes": [541611]}`,
		`{"name": 7}`,
		`{not json`,
	} {
		_, err := Parse([]byte(data))
		if err == nil {
			t.Errorf("Parse(%s) succeeded, want invalid_profile", data)
			continue
		}
		if ae, ok := apierrors.As(err); !ok || ae.Code != "invalid_profile" {
			t.Errorf("Parse(%s) error = %v, want invalid_profile", data, err)
		}
	}
	if _, err := Load("/nonexistent/profile.json"); err == nil {
		t.Error("Load of missing file succeeded, want invalid_profile")
	} else if ae, ok := apierrors.As(err); !ok || ae.Code != "invalid_profile" {
		t.Errorf("Load missing file error = %v, want invalid_profile", err)
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(bad); err == nil {
		t.Error("Load of malformed JSON succeeded, want invalid_profile")
	}
}

// Spec 002 TC-M4: the shipped Michigan example profile is marked
// provisional, is keyword-based, and carries no commodity codes (no
// SIGMA commodity-code selections exist in Axiovex's records).
func TestTCM4MichiganExampleProfileIsProvisional(t *testing.T) {
	path := filepath.Join("..", "..", "examples", "axiovex-michigan-profile.json")
	p, err := Load(path)
	if err != nil {
		t.Fatalf("load Michigan example profile: %v", err)
	}
	if !strings.Contains(p.Name, "PROVISIONAL") {
		t.Errorf("Michigan profile name %q is not marked provisional", p.Name)
	}
	if len(p.Keywords) == 0 {
		t.Error("Michigan profile has no keywords")
	}
	if len(p.CommodityCodes) != 0 {
		t.Errorf("Michigan profile claims commodity codes: %v", p.CommodityCodes)
	}
}
