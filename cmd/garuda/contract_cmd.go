// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/myshra777-ai/garuda/internal/contract"
	"github.com/spf13/cobra"
)

var (
	contractJSONFlag         bool
	contractFailMismatchFlag bool
	contractFailBreakingFlag bool
)

var contractCmd = &cobra.Command{
	Use:   "contract",
	Short: "P5 Contract Intelligence: scan API specs, detect ghost dependencies & contractual holes, and diff OpenAPI contracts",
}

var contractScanCmd = &cobra.Command{
	Use:   "scan [path]",
	Short: "Scan OpenAPI, Protobuf, GraphQL specs and code routes for contractual holes, undocumented endpoints, and ghost dependencies",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		target := "."
		if len(args) == 1 {
			target = args[0]
		}
		report, err := contract.AnalyzeRepository(target)
		if err != nil {
			return err
		}
		if contractJSONFlag {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			if err := enc.Encode(report); err != nil {
				return err
			}
		} else {
			fmt.Print(contract.FormatReportMarkdown(report))
		}
		if contractFailMismatchFlag && report.Summary.TotalMismatches > 0 {
			return fmt.Errorf("found %d contract mismatch(es)", report.Summary.TotalMismatches)
		}
		return nil
	},
}

var contractDiffCmd = &cobra.Command{
	Use:   "diff <base-spec> <head-spec>",
	Short: "Detect breaking API contract changes between two OpenAPI specifications",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		diff, err := contract.DiffOpenAPIFiles(args[0], args[1])
		if err != nil {
			return err
		}
		if contractJSONFlag {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			if err := enc.Encode(diff); err != nil {
				return err
			}
		} else {
			fmt.Print(contract.FormatDiffMarkdown(diff))
		}
		if contractFailBreakingFlag && diff.BreakingCount > 0 {
			return fmt.Errorf("found %d breaking contract change(s)", diff.BreakingCount)
		}
		return nil
	},
}

var contractExportTSCmd = &cobra.Command{
	Use:   "export-ts <go-file>",
	Short: "Deterministically generate TypeScript interface contracts from a Go source file",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		src, err := os.ReadFile(args[0])
		if err != nil {
			return err
		}
		ts, err := contract.NewTypeExporter().GenerateTypeScript(string(src))
		if err != nil {
			return err
		}
		fmt.Print(ts)
		return nil
	},
}

func init() {
	contractScanCmd.Flags().BoolVar(&contractJSONFlag, "json", false, "Emit structured JSON report")
	contractScanCmd.Flags().BoolVar(&contractFailMismatchFlag, "fail-on-mismatch", false, "Exit non-zero if any contract mismatch is found")

	contractDiffCmd.Flags().BoolVar(&contractJSONFlag, "json", false, "Emit structured JSON diff report")
	contractDiffCmd.Flags().BoolVar(&contractFailBreakingFlag, "fail-on-breaking", false, "Exit non-zero if any breaking contract change is detected")

	contractCmd.AddCommand(contractScanCmd, contractDiffCmd, contractExportTSCmd)
	rootCmd.AddCommand(contractCmd)
}
