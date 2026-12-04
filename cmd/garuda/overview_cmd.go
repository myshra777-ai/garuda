// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/myshra777-ai/garuda/internal/overview"
	"github.com/spf13/cobra"
)

var (
	overviewJSONFlag    bool
	overviewMeetingFlag bool
)

var overviewCmd = &cobra.Command{
	Use:   "overview [path]",
	Short: "P6 Company Brain: instant human- and agent-readable architectural summary (supports --meeting and --json)",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		target := "."
		if len(args) == 1 {
			target = args[0]
		}
		rep, err := overview.Build(target)
		if err != nil {
			return err
		}
		if overviewJSONFlag {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(rep)
		}
		fmt.Print(overview.FormatMarkdown(rep, overviewMeetingFlag))
		return nil
	},
}

func init() {
	overviewCmd.Flags().BoolVar(&overviewJSONFlag, "json", false, "Emit structured JSON overview")
	overviewCmd.Flags().BoolVar(&overviewMeetingFlag, "meeting", false, "Render concise executive Meeting Mode summary")
	rootCmd.AddCommand(overviewCmd)
}
