// Package ledger is the seen ledger shared by all three scanners: one
// JSON object per line in a JSONL file, keyed by the record's ID.
//
// A record is new when its ID is absent. It is updated when its
// last-updated value advanced past the ledger's, or when the SHA-256
// hash of its normalized record differs from the ledger's recordHash.
// FirstSeen is set once and never moves. The on-disk line shape is the
// one the original Python build wrote (noticeId, firstSeen,
// lastUpdated, recordHash, title, responseDeadLine), so a ledger
// written by either implementation stays readable by the other.
package ledger

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
)

// Entry is one ledger line.
type Entry struct {
	ID               string  `json:"noticeId"`
	FirstSeen        string  `json:"firstSeen"`
	LastUpdated      *string `json:"lastUpdated"`
	RecordHash       string  `json:"recordHash"`
	Title            string  `json:"title"`
	ResponseDeadLine *string `json:"responseDeadLine"`
}

// RecordHash is the SHA-256 of a record's canonical JSON form.
func RecordHash(canonical []byte) string {
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:])
}

// Load reads a ledger file into a map keyed by ID. A missing file is an
// empty ledger.
func Load(path string) (map[string]*Entry, error) {
	entries := map[string]*Entry{}
	fh, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return entries, nil
		}
		return nil, err
	}
	defer fh.Close()
	scanner := bufio.NewScanner(fh)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var entry Entry
		if err := json.Unmarshal(line, &entry); err != nil {
			return nil, err
		}
		entries[entry.ID] = &entry
	}
	return entries, scanner.Err()
}

// Classification of a record against the ledger.
const (
	New       = "new"
	Updated   = "updated"
	Unchanged = "unchanged"
)

// Classify returns New, Updated, or Unchanged for one record.
// lastUpdated is the record's own last-updated value (may be nil);
// hash is RecordHash of its normalized form.
func Classify(entries map[string]*Entry, id string, lastUpdated *string, hash string) string {
	entry, ok := entries[id]
	if !ok {
		return New
	}
	if lastUpdated != nil && entry.LastUpdated != nil && *lastUpdated > *entry.LastUpdated {
		return Updated
	}
	if hash != entry.RecordHash {
		return Updated
	}
	return Unchanged
}

// Apply inserts or refreshes the ledger entry for a record, in place,
// preserving FirstSeen.
func Apply(entries map[string]*Entry, id, title string, deadline, lastUpdated *string, hash, today string) {
	firstSeen := today
	if existing, ok := entries[id]; ok {
		firstSeen = existing.FirstSeen
	}
	entries[id] = &Entry{
		ID:               id,
		FirstSeen:        firstSeen,
		LastUpdated:      lastUpdated,
		RecordHash:       hash,
		Title:            title,
		ResponseDeadLine: deadline,
	}
}

// Save writes the ledger atomically: a temp file in the same folder,
// then a rename. Lines are sorted by ID.
func Save(path string, entries map[string]*Entry) error {
	folder := filepath.Dir(path)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(folder, ".ledger-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op after a successful rename
	ids := make([]string, 0, len(entries))
	for id := range entries {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	writer := bufio.NewWriter(tmp)
	for _, id := range ids {
		line, err := json.Marshal(entries[id])
		if err != nil {
			tmp.Close()
			return err
		}
		if _, err := writer.Write(append(line, '\n')); err != nil {
			tmp.Close()
			return err
		}
	}
	if err := writer.Flush(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
