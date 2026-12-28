// Command grants-intel is the grants-intelligence MCP server and
// CLI: it searches federal grant opportunities on Grants.gov's
// public API (search2) with a filter profile and a seen ledger, so
// repeated scans report only what is new or changed.
//
// INTELLIGENCE ONLY. This server is for visibility and research. It
// never submits, starts, or prepares an application, and nothing in
// it presents Axiovex Systems, LLC as a grant applicant: Axiovex's
// SAM.gov registration carries a Financial Assistance Response of
// "No". See specs/003-grants-intelligence.
//
// Usage:
//
//	grants-intel                     run the MCP server on stdio
//	grants-intel scan [flags]        run one scan and print the digest
//	grants-intel --version           print the suite version
//
// Scan flags: --profile PATH, --ledger PATH. Exit codes: 0 on
// success (including an empty scan), 2 on a scanner error. The
// profile comes from --profile, else the GRANTS_INTEL_PROFILE
// environment variable, else the default unfiltered profile. The
// Grants.gov search API is public and needs no key.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/apierrors"
	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/grants"
	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/mcpx"
	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/profile"
	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/version"
)

const intelligenceNote = "Grants intelligence only: visibility and research. This tool never submits, starts, or prepares an application, and Axiovex Systems, LLC is not a grant applicant (its SAM.gov Financial Assistance Response is No)."

func resolveProfile(path string) (*profile.Profile, error) {
	if path == "" {
		path = os.Getenv("GRANTS_INTEL_PROFILE")
	}
	if path != "" {
		return profile.Load(path)
	}
	return profile.Default, nil
}

func ledgerPath() string {
	if path := os.Getenv("GRANTS_INTEL_LEDGER"); path != "" {
		return path
	}
	return grants.DefaultLedgerPath
}

type searchArgs struct {
	Keyword            string   `json:"keyword"`
	OppStatuses        []string `json:"opp_statuses"`
	Eligibilities      []string `json:"eligibilities"`
	Agencies           []string `json:"agencies"`
	FundingCategories  []string `json:"funding_categories"`
	FundingInstruments []string `json:"funding_instruments"`
	Rows               int      `json:"rows"`
	StartRecordNum     int      `json:"start_record_num"`
}

type getArgs struct {
	ID string `json:"id"`
}

type scanArgs struct {
	ProfilePath string `json:"profile_path"`
}

func tools(poster *grants.HTTPPoster) []mcpx.Tool {
	return []mcpx.Tool{
		{
			Name:        "search_opportunities",
			Description: "Search Grants.gov grant opportunities for intelligence and research only (never to apply). keyword is a full-text search. opp_statuses, eligibilities, agencies, funding_categories, and funding_instruments take Grants.gov codes and filter server-side. Returns one page; rows defaults to 25. " + intelligenceNote,
			InputSchema: mcpx.Schema(`{
				"type": "object",
				"properties": {
					"keyword": {"type": "string"},
					"opp_statuses": {"type": "array", "items": {"type": "string"}},
					"eligibilities": {"type": "array", "items": {"type": "string"}},
					"agencies": {"type": "array", "items": {"type": "string"}},
					"funding_categories": {"type": "array", "items": {"type": "string"}},
					"funding_instruments": {"type": "array", "items": {"type": "string"}},
					"rows": {"type": "integer"},
					"start_record_num": {"type": "integer"}
				}
			}`),
			Handler: func(_ context.Context, args json.RawMessage) string {
				return mcpx.Guard(func() (any, error) {
					a, err := mcpx.Decode[searchArgs](args)
					if err != nil {
						return nil, err
					}
					rows := a.Rows
					if rows == 0 {
						rows = 25
					}
					return grants.Search(poster, poster.SearchURL, a.Keyword, grants.SearchFilters{
						Statuses:           a.OppStatuses,
						Eligibilities:      a.Eligibilities,
						Agencies:           a.Agencies,
						FundingCategories:  a.FundingCategories,
						FundingInstruments: a.FundingInstruments,
					}, rows, a.StartRecordNum)
				})
			},
		},
		{
			Name:        "get_opportunity",
			Description: "Fetch one Grants.gov opportunity's detail by its numeric ID, for research only. " + intelligenceNote,
			InputSchema: mcpx.Schema(`{
				"type": "object",
				"properties": {"id": {"type": "string"}},
				"required": ["id"]
			}`),
			Handler: func(_ context.Context, args json.RawMessage) string {
				return mcpx.Guard(func() (any, error) {
					a, err := mcpx.Decode[getArgs](args)
					if err != nil {
						return nil, err
					}
					return grants.GetOpportunity(poster, poster.FetchURL, a.ID)
				})
			},
		},
		{
			Name:        "scan_new",
			Description: "Run a grants profile scan and return only opportunities that are new or changed since the last scan with the same ledger. The profile (keywords, agencies, eligibilities, statuses) comes from profile_path, else the GRANTS_INTEL_PROFILE environment variable, else the default profile. Updates the seen ledger as a side effect. " + intelligenceNote,
			InputSchema: mcpx.Schema(`{
				"type": "object",
				"properties": {"profile_path": {"type": "string"}}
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
					return grants.RunScan(poster, grants.ScanOptions{
						LedgerPath: ledgerPath(),
						Profile:    prof,
						SearchURL:  poster.SearchURL,
					})
				})
			},
		},
	}
}

func runScanCLI(args []string) int {
	fs := flag.NewFlagSet("scan", flag.ContinueOnError)
	profilePath := fs.String("profile", "", "filter profile JSON path (or set GRANTS_INTEL_PROFILE)")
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
	poster := grants.NewHTTPPoster()
	result, err := grants.RunScan(poster, grants.ScanOptions{
		LedgerPath: ledgerFile,
		Profile:    prof,
		SearchURL:  poster.SearchURL,
	})
	if err != nil {
		return cliError(err)
	}
	fmt.Print(grants.RenderDigest(result))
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
			fmt.Println("grants-intel", version.Version)
			return
		}
	}
	poster := grants.NewHTTPPoster()
	if err := mcpx.Serve("axiovex-grants-intel", tools(poster)); err != nil {
		fmt.Fprintln(os.Stderr, "server error:", err)
		os.Exit(1)
	}
}
