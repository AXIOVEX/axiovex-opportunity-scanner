// Package michigan is the Michigan state opportunity scanner:
// normalized Michigan solicitation records, the Source interface a
// Michigan data route implements, the shipped SIGMA source, and the
// scan path behind the michigan-scanner MCP server and CLI.
//
// Route finding (spec 002, researched 2026-12-28): Michigan state
// solicitations are published only in SIGMA Vendor Self Service
// (VSS). SIGMA VSS has no public API and no public data feed; its
// public solicitation search is a stateful, proprietary web UI
// protocol (CGI Advantage "Sofia") at sigma.michigan.gov. The
// michigan.gov Vendor Opportunity Dashboard is a Power BI
// publish-to-web embed with no supported data API, and MITN /
// BidNet Direct gates detail access behind registration and
// restricts automated access in its terms. Under this project's
// constraints (no authenticated scraping, no credential use, no
// bypassing access controls or bot checks, no automating a web UI
// protocol), there is no lawful programmatic public route today.
//
// The shipped SigmaSource therefore returns route_unavailable, and
// the server is complete and tested against the Source interface
// with fixture sources. When a lawful route appears (an official
// feed, a published dataset, or a licensed API), it lands as a new
// Source implementation without changing the tools, the profile, or
// the ledger. The full finding is in specs/002-michigan-scanner.
package michigan

import (
	"context"
	"encoding/json"

	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/apierrors"
)

// Record is the normalized Michigan solicitation shape.
type Record struct {
	ID               string   `json:"id"`
	Title            string   `json:"title"`
	Buyer            string   `json:"buyer"`
	Status           string   `json:"status"`
	PostedDate       *string  `json:"postedDate"`
	ResponseDeadLine *string  `json:"responseDeadLine"`
	CommodityCodes   []string `json:"commodityCodes"`
	UILink           string   `json:"uiLink"`
	Description      string   `json:"description"`
}

// CanonicalJSON is the record's canonical form for ledger hashing.
func (r Record) CanonicalJSON() []byte {
	data, _ := json.Marshal(r)
	return data
}

// Query is what a scan asks a Source for: the profile's keywords and
// commodity codes.
type Query struct {
	Keywords       []string
	CommodityCodes []string
}

// Source is a Michigan solicitation data route. Implementations must
// be lawful public routes: no authenticated scraping, no credential
// use, no access-control or bot-check bypass.
type Source interface {
	Search(ctx context.Context, q Query) ([]Record, error)
	Fetch(ctx context.Context, id string) (Record, error)
}

// RouteUnavailableMessage is the finding, in one paragraph.
const RouteUnavailableMessage = "no lawful programmatic public route to Michigan SIGMA VSS solicitations exists today: SIGMA VSS publishes no public API or feed, its public search is a stateful proprietary web UI protocol, the michigan.gov Vendor Opportunity Dashboard is a Power BI embed with no supported data API, and MITN/BidNet gates access behind registration. See specs/002-michigan-scanner for the full finding. The server, profile, and ledger are complete; a lawful route lands as a new Source implementation."

// SigmaSource is the shipped Michigan source. Until a lawful
// programmatic route exists, every call fails with
// route_unavailable rather than scraping the SIGMA web UI.
type SigmaSource struct{}

// Search implements Source.
func (SigmaSource) Search(context.Context, Query) ([]Record, error) {
	return nil, apierrors.New("route_unavailable", RouteUnavailableMessage)
}

// Fetch implements Source.
func (SigmaSource) Fetch(context.Context, string) (Record, error) {
	return Record{}, apierrors.New("route_unavailable", RouteUnavailableMessage)
}
