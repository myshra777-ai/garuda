// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/myshra777-ai/garuda/internal/history"
	"github.com/spf13/cobra"
)

var (
	historyRepoFlag           string
	historyLimitFlag          int
	historySinceFlag          string
	historyFileFlag           string
	historyLineFlag           int
	historyIncludeAuthorsFlag bool
	historyJSONFlag           bool
)

var historyCmd = &cobra.Command{
	Use:   "history",
	Short: "P11 Change History: bounded git window, git-blame finding origin, and historical decisions",
	Long: `Inspect a bounded incremental window of git history, attribute a specific
file:line finding to the commit and date that introduced it (via git blame),
and list architectural decisions recorded in commit messages and docs/adr.

Author identity (name/email) is omitted by default; pass --include-authors to opt in.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := context.Background()
		repoDir := strings.TrimSpace(historyRepoFlag)
		if repoDir == "" {
			repoDir = "."
		}

		// Single-finding git-blame attribution mode
		if strings.TrimSpace(historyFileFlag) != "" {
			origin, err := history.AttributeFinding(ctx, repoDir, historyFileFlag, historyLineFlag, historyIncludeAuthorsFlag)
			if err != nil {
				return err
			}
			if historyJSONFlag {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(origin)
			}
			fmt.Printf("Finding origin (%s:%d)\n", origin.File, origin.Line)
			fmt.Printf("  Commit:  %s (%s)\n", origin.ShortSHA, origin.CommitSHA)
			fmt.Printf("  Date:    %s\n", origin.Date)
			if origin.Summary != "" {
				fmt.Printf("  Summary: %s\n", origin.Summary)
			}
			if historyIncludeAuthorsFlag && origin.AuthorName != "" {
				fmt.Printf("  Author:  %s <%s>\n", origin.AuthorName, origin.AuthorEmail)
			}
			fmt.Printf("  Method:  %s\n", origin.VerifiedMethod)
			return nil
		}

		rep, err := history.ScanWindow(ctx, history.Options{
			RepoDir:        repoDir,
			MaxCommits:     historyLimitFlag,
			SinceCommit:    historySinceFlag,
			IncludeAuthors: historyIncludeAuthorsFlag,
		})
		if err != nil {
			return err
		}

		if historyJSONFlag {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(rep)
		}

		fmt.Printf("\nGARUDA CHANGE HISTORY (%s)\n", rep.RepoDir)
		fmt.Println(strings.Repeat("━", 65))
		fmt.Printf("HEAD:      %s\n", rep.HeadCommit)
		fmt.Printf("Window:    %d commit(s) (limit %d, incremental=%v, authors=%v)\n",
			rep.CommitCount, rep.MaxCommits, rep.Incremental, rep.IncludeAuthors)
		fmt.Printf("Decisions: %d recorded in commits and docs\n", len(rep.ExtractedDecisions))

		if len(rep.ExtractedDecisions) > 0 {
			fmt.Println("\nRecorded Decisions:")
			for i, d := range rep.ExtractedDecisions {
				if i >= 15 {
					fmt.Printf("  ... and %d more\n", len(rep.ExtractedDecisions)-15)
					break
				}
				fmt.Printf("  • [%s] %s (%s: %s)\n", d.ID, d.Title, d.SourceKind, d.SourceRef)
			}
		}
		fmt.Println(strings.Repeat("━", 65))
		return nil
	},
}

func init() {
	historyCmd.Flags().StringVar(&historyRepoFlag, "repo", ".", "Repository directory to inspect")
	historyCmd.Flags().IntVar(&historyLimitFlag, "limit", history.DefaultMaxCommits, "Maximum commits in bounded history window")
	historyCmd.Flags().StringVar(&historySinceFlag, "since", "", "Incremental cursor commit SHA (scans since..HEAD)")
	historyCmd.Flags().StringVar(&historyFileFlag, "file", "", "Attribute a specific file path via git blame")
	historyCmd.Flags().IntVar(&historyLineFlag, "line", 1, "1-based line number for --file attribution")
	historyCmd.Flags().BoolVar(&historyIncludeAuthorsFlag, "include-authors", false, "Include commit author names/emails (off by default)")
	historyCmd.Flags().BoolVarP(&historyJSONFlag, "json", "j", false, "Output in structured JSON format")
	rootCmd.AddCommand(historyCmd)
}
