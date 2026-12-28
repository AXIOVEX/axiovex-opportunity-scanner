// Command michigan-scanner is the Michigan state opportunity
// scanner: an MCP server (stdio) plus a scan CLI that share the
// suite's profile, ledger, and digest pattern.
//
// Route status (spec 002, researched 2026-12-28): Michigan state
// solicitations live only in SIGMA Vendor Self Service, which has no
// public API or feed; its public search is a stateful proprietary
// web UI protocol. Under this project's constraints (no
// authenticated scraping, no credential use, no bypassing access
// controls or bot checks), no lawful programmatic route exists
// today, so the shipped source returns route_unavailable and the
// server is complete against the Source interface. See
// specs/002-michigan-scanner for the full finding.
//
// Usage:
//
//	michigan-scanner                 run the MCP server on stdio
//	michigan-scanner scan [flags]    run one scan and print the digest
//	michigan-scanner --version       print the suite version
//
// Scan flags: --profile PATH, --ledger PATH. Exit codes: 0 on
// success, 2 on a scanner error (today: route_unavailable). The
// profile comes from --profile, else the MICHIGAN_SCANNER_PROFILE
// environment variable, else the default unfiltered profile.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/apierrors"
	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/mcpx"
	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/michigan"
	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/profile"
	"github.com/AXIOVEX/axiovex-opportunity-scanner/internal/version"
)

func resolveProfile(path string) (*profile.Profile, error) {
	if path == "" {
		path = os.Getenv("MICHIGAN_SCANNER_PROFILE")
	}
	if path != "" {
		return profile.Load(path)
	}
	return profile.Default, nil
}

func ledgerPath() string {
	if path := os.Getenv("MICHIGAN_SCANNER_LEDGER"); path != "" {
		return path
	}
	return michigan.DefaultLedgerPath
}

type searchArgs struct {
	Keywords       []string `json:"keywords"`
	CommodityCodes []string `json:"commodity_codes"`
}

type getArgs struct {
	ID string `json:"id"`
}

type scanArgs struct {
	ProfilePath string `json:"profile_path"`
}

func tools(source michigan.Source) []mcpx.Tool {
	return []mcpx.Tool{
		{
			Name:        "search_opportunities",
			Description: "Search Michigan state solicitations by keywords and NIGP commodity codes. Route status: SIGMA VSS has no lawful programmatic public route today, so this returns a route_unavailable error object until one exists (spec 002).",
			InputSchema: mcpx.Schema(`{
				"type": "object",
				"properties": {
					"keywords": {"type": "array", "items": {"type": "string"}},
					"commodity_codes": {"type": "array", "items": {"type": "string"}}
				}
			}`),
			Handler: func(ctx context.Context, args json.RawMessage) string {
				return mcpx.Guard(func() (any, error) {
					a, err := mcpx.Decode[searchArgs](args)
					if err != nil {
						return nil, err
					}
					records, err := source.Search(ctx, michigan.Query{
						Keywords:       a.Keywords,
						CommodityCodes: a.CommodityCodes,
					})
					if err != nil {
						return nil, err
					}
					if records == nil {
						records = []michigan.Record{}
					}
					return map[string]any{"returned": len(records), "records": records}, nil
				})
			},
		},
		{
			Name:        "get_opportunity",
			Description: "Fetch one Michigan solicitation by its ID. Returns route_unavailable until a lawful programmatic route exists (spec 002).",
			InputSchema: mcpx.Schema(`{
				"type": "object",
				"properties": {"id": {"type": "string"}},
				"required": ["id"]
			}`),
			Handler: func(ctx context.Context, args json.RawMessage) string {
				return mcpx.Guard(func() (any, error) {
					a, err := mcpx.Decode[getArgs](args)
					if err != nil {
						return nil, err
					}
					return source.Fetch(ctx, a.ID)
				})
			},
		},
		{
			Name:        "scan_new",
			Description: "Run a Michigan profile scan and return only solicitations that are new or changed since the last scan with the same ledger. The profile comes from profile_path, else the MICHIGAN_SCANNER_PROFILE environment variable, else the default profile. Returns route_unavailable until a lawful programmatic route exists (spec 002).",
			InputSchema: mcpx.Schema(`{
				"type": "object",
				"properties": {"profile_path": {"type": "string"}}
			}`),
			Handler: func(ctx context.Context, args json.RawMessage) string {
				return mcpx.Guard(func() (any, error) {
					a, err := mcpx.Decode[scanArgs](args)
					if err != nil {
						return nil, err
					}
					prof, err := resolveProfile(a.ProfilePath)
					if err != nil {
						return nil, err
					}
					return michigan.RunScan(ctx, source, michigan.ScanOptions{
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
	profilePath := fs.String("profile", "", "filter profile JSON path (or set MICHIGAN_SCANNER_PROFILE)")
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
	source := michigan.SigmaSource{}
	result, err := michigan.RunScan(context.Background(), source, michigan.ScanOptions{
		LedgerPath: ledgerFile,
		Profile:    prof,
	})
	if err != nil {
		return cliError(err)
	}
	fmt.Print(michigan.RenderDigest(result))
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
			fmt.Println("michigan-scanner", version.Version)
			return
		}
	}
	source := michigan.SigmaSource{}
	if err := mcpx.Serve("axiovex-michigan-scanner", tools(source)); err != nil {
		fmt.Fprintln(os.Stderr, "server error:", err)
		os.Exit(1)
	}
}
