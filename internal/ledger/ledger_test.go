package ledger

import (
	"path/filepath"
	"testing"
)

func strptr(s string) *string { return &s }

func TestLoadMissingIsEmpty(t *testing.T) {
	entries, err := Load(filepath.Join(t.TempDir(), "nope.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("entries = %d, want 0", len(entries))
	}
}

func TestClassifyAndFirstSeenPreserved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "seen.jsonl")
	entries := map[string]*Entry{}
	if got := Classify(entries, "A", strptr("2026-12-20"), "h1"); got != New {
		t.Fatalf("classify absent = %s, want new", got)
	}
	Apply(entries, "A", "Title A", strptr("2027-01-15"), strptr("2026-12-20"), "h1", "2026-12-28")
	if got := Classify(entries, "A", strptr("2026-12-20"), "h1"); got != Unchanged {
		t.Errorf("classify same = %s, want unchanged", got)
	}
	if got := Classify(entries, "A", strptr("2026-12-27"), "h1"); got != Updated {
		t.Errorf("classify advanced date = %s, want updated", got)
	}
	if got := Classify(entries, "A", strptr("2026-12-20"), "h2"); got != Updated {
		t.Errorf("classify hash change = %s, want updated", got)
	}
	Apply(entries, "A", "Title A revised", strptr("2027-01-15"), strptr("2026-12-27"), "h2", "2026-12-29")
	if entries["A"].FirstSeen != "2026-12-28" {
		t.Errorf("firstSeen = %s, want 2026-12-28 (never moves)", entries["A"].FirstSeen)
	}
	if err := Save(path, entries); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded["A"].RecordHash != "h2" || loaded["A"].Title != "Title A revised" {
		t.Errorf("round trip = %+v", loaded["A"])
	}
}
