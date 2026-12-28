// Command samgov-scanner is the SAM.gov contract opportunity
// scanner: an MCP server (stdio) over the SAM.gov Get Opportunities
// API v2, plus a scan CLI that shares the scan_new code path.
//
// Usage:
//
//	samgov-scanner                     run the MCP server on stdio
//	samgov-scanner scan [flags]        run one scan and print the digest
//	samgov-scanner --version           print the suite version
//
// Scan flags: --days N (default 7), --from YYYY-MM-DD, --to
// YYYY-MM-DD, --profile PATH, --ledger PATH. Exit codes: 0 on success
// (including an empty scan), 2 on a scanner error. The API key is
// never a flag: it comes from the transport (connector exchange, or
// the SAM_GOV_API_KEY environment variable). The profile comes from
// --profile, else the SAMGOV_SCANNER_PROFILE environment variable,
// else the default unfiltered profile.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/apierrors"
	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/mcpx"
	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/profile"
	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/samgov"
	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/version"
)

func resolveProfile(path string) (*profile.Profile, error) {
	if path == "" {
		path = os.Getenv("SAMGOV_SCANNER_PROFILE")
	}
	if path != "" {
		return profile.Load(path)
	}
	return profile.Default, nil
}

func ledgerPath() string {
	if path := os.Getenv("SAMGOV_SCANNER_LEDGER"); path != "" {
		return path
	}
	return samgov.DefaultLedgerPath
}

type searchArgs struct {
	PostedFrom  string   `json:"posted_from"`
	PostedTo    string   `json:"posted_to"`
	NAICSCodes  []string `json:"naics_codes"`
	PSCCode     string   `json:"psc_code"`
	SetAside    string   `json:"set_aside"`
	NoticeTypes []string `json:"notice_types"`
	Keyword     string   `json:"keyword"`
	State       string   `json:"state"`
	Limit       *int     `json:"limit"`
	Offset      int      `json:"offset"`
}

type getArgs struct {
	NoticeID string `json:"notice_id"`
}

type scanArgs struct {
	PostedFrom  *string `json:"posted_from"`
	PostedTo    *string `json:"posted_to"`
	Days        *int    `json:"days"`
	ProfilePath string  `json:"profile_path"`
}

func tools(transport *samgov.Transport) []mcpx.Tool {
	return []mcpx.Tool{
		{
			Name:        "search_opportunities",
			Description: "Search SAM.gov contract opportunities. Dates are ISO (YYYY-MM-DD). naics_codes takes several codes (one request each, merged). set_aside is one SAM.gov typeOfSetAside code (SBA = total small business). notice_types takes API ptype codes (o, k, r, p). Procurement notices only.",
			InputSchema: mcpx.Schema(`{
				"type": "object",
				"properties": {
					"posted_from": {"type": "string"},
					"posted_to": {"type": "string"},
					"naics_codes": {"type": "array", "items": {"type": "string"}},
					"psc_code": {"type": "string"},
					"set_aside": {"type": "string"},
					"notice_types": {"type": "array", "items": {"type": "string"}},
					"keyword": {"type": "string"},
					"state": {"type": "string"},
					"limit": {"type": "integer"},
					"offset": {"type": "integer"}
				},
				"required": ["posted_from", "posted_to"]
			}`),
			Handler: func(_ context.Context, args json.RawMessage) string {
				return mcpx.Guard(func() (any, error) {
					a, err := mcpx.Decode[searchArgs](args)
					if err != nil {
						return nil, err
					}
					limit := 100
					if a.Limit != nil {
						limit = *a.Limit
					}
					return samgov.Search(transport.FetchJSON, a.PostedFrom, a.PostedTo, samgov.SearchOptions{
						PSCCode:     a.PSCCode,
						SetAside:    a.SetAside,
						NoticeTypes: a.NoticeTypes,
						Keyword:     a.Keyword,
						State:       a.State,
						Limit:       &limit,
						Offset:      a.Offset,
					}, a.NAICSCodes)
				})
			},
		},
		{
			Name:        "get_opportunity",
			Description: "Fetch one SAM.gov notice by its noticeId.",
			InputSchema: mcpx.Schema(`{
				"type": "object",
				"properties": {"notice_id": {"type": "string"}},
				"required": ["notice_id"]
			}`),
			Handler: func(_ context.Context, args json.RawMessage) string {
				return mcpx.Guard(func() (any, error) {
					a, err := mcpx.Decode[getArgs](args)
					if err != nil {
						return nil, err
					}
					return samgov.GetOpportunity(transport.FetchJSON, a.NoticeID)
				})
			},
		},
		{
			Name:        "scan_new",
			Description: "Run a profile scan and return only notices that are new or changed since the last scan with the same ledger. With no dates, scans the last days days (default 7). The profile comes from profile_path, else the SAMGOV_SCANNER_PROFILE environment variable, else the default unfiltered profile. Updates the seen ledger as a side effect.",
			InputSchema: mcpx.Schema(`{
				"type": "object",
				"properties": {
					"posted_from": {"type": "string"},
					"posted_to": {"type": "string"},
					"days": {"type": "integer"},
					"profile_path": {"type": "string"}
				}
			}`),
			Handler: func(_ context.Context, args json.RawMessage) string {
				return mcpx.Guard(func() (any, error) {
					a, err := mcpx.Decode[scanArgs](args)
					if err != nil {
						return nil, err
					}
					prof, err := resolveProfile(a.ProfilePath)
					if err != nil {
						return nil, err
					}
					days := 7
					if a.Days != nil {
						days = *a.Days
					}
					from, to := "", ""
					if a.PostedFrom != nil {
						from = *a.PostedFrom
					}
					if a.PostedTo != nil {
						to = *a.PostedTo
					}
					return samgov.RunScan(transport.FetchJSON, samgov.ScanOptions{
						PostedFrom: from,
						PostedTo:   to,
						Days:       days,
						LedgerPath: ledgerPath(),
						Profile:    prof,
					})
				})
			},
		},
	}
}

func runScanCLI(args []string) int {
	fs := flag.NewFlagSet("scan", flag.ContinueOnError)
	days := fs.Int("days", 7, "window length in days ending today")
	postedFrom := fs.String("from", "", "window start, ISO date")
	postedTo := fs.String("to", "", "window end, ISO date")
	profilePath := fs.String("profile", "", "filter profile JSON path (or set SAMGOV_SCANNER_PROFILE)")
	ledger := fs.String("ledger", "", "seen-ledger path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	prof, err := resolveProfile(*profilePath)
	if err != nil {
		return cliError(err)
	}
	ledgerFile := *ledger
	if ledgerFile == "" {
		ledgerFile = ledgerPath()
	}
	transport := samgov.NewTransport()
	result, err := samgov.RunScan(transport.FetchJSON, samgov.ScanOptions{
		PostedFrom: *postedFrom,
		PostedTo:   *postedTo,
		Days:       *days,
		LedgerPath: ledgerFile,
		Profile:    prof,
	})
	if err != nil {
		return cliError(err)
	}
	fmt.Print(samgov.RenderDigest(result))
	return 0
}

func cliError(err error) int {
	if ae, ok := apierrors.As(err); ok {
		fmt.Fprintf(os.Stderr, "scan failed [%s]: %s\n", ae.Code, ae.Message)
	} else {
		fmt.Fprintf(os.Stderr, "scan failed [internal_error]: %v\n", err)
	}
	return 2
}

func main() {
	args := os.Args[1:]
	if len(args) > 0 {
		switch args[0] {
		case "scan":
			os.Exit(runScanCLI(args[1:]))
		case "--version", "version":
			fmt.Println("samgov-scanner", version.Version)
			return
		}
	}
	transport := samgov.NewTransport()
	if err := mcpx.Serve("axiovex-opportunity-scanner", tools(transport)); err != nil {
		fmt.Fprintln(os.Stderr, "server error:", err)
		os.Exit(1)
	}
}
