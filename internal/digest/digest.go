// Package digest renders a scan result as the plain-text digest the
// CLIs print: a header line with the window and counts, then a New
// section and an Updated section of preformatted record blocks. The
// shape is the one spec 001 defines for the SAM.gov scan report; the
// other two scanners reuse it so their output composes.
package digest

import "strings"

// Render assembles the digest. header is the scan's one-line summary;
// newBlocks and updatedBlocks are preformatted per-record blocks.
func Render(header string, newBlocks, updatedBlocks []string) string {
	var lines []string
	lines = append(lines, header, "")
	if len(newBlocks) > 0 {
		lines = append(lines, "New:")
		lines = append(lines, newBlocks...)
		lines = append(lines, "")
	}
	if len(updatedBlocks) > 0 {
		lines = append(lines, "Updated:")
		lines = append(lines, updatedBlocks...)
		lines = append(lines, "")
	}
	if len(newBlocks) == 0 && len(updatedBlocks) == 0 {
		lines = append(lines, "No new or updated notices.")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), " \t\r\n") + "\n"
}
