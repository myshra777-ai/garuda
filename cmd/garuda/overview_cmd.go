// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/myshra777-ai/garuda/internal/overview"
	"github.com/myshra777-ai/garuda/internal/store"
	"github.com/spf13/cobra"
)

var (
	overviewJSONFlag      bool
	overviewMeetingFlag   bool
	overviewWorkspaceFlag string
)

var overviewCmd = &cobra.Command{
	Use:   "overview [path]",
	Short: "P6 Company Brain: instant human- and agent-readable architectural summary (supports --workspace, --meeting, and --json)",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		target := "."
		if len(args) == 1 {
			target = args[0]
		}
		wsName := strings.TrimSpace(overviewWorkspaceFlag)
		if wsName == "" {
			wsName = getWorkspaceName()
		}
		var rep *overview.Report
		if wsName != "" {
			ctx := context.Background()
			if st, err := store.NewPostgresStore(getDBURL()); err == nil {
				defer st.Close()
				tenantID := getTenantID()
				if wsID, _, rErr := st.ResolveWorkspaceTarget(ctx, tenantID, wsName); rErr == nil {
					if built, bErr := overview.BuildWithStore(ctx, st, tenantID, wsID, wsName, target); bErr == nil {
						rep = built
					}
				}
			}
		}
		if rep == nil {
			var err error
			rep, err = overview.Build(target)
			if err != nil {
				return err
			}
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
	overviewCmd.Flags().StringVarP(&overviewWorkspaceFlag, "workspace", "w", "", "Workspace name to enrich overview with AST hubs, entrypoints, bridges, and directives")
	rootCmd.AddCommand(overviewCmd)
}
