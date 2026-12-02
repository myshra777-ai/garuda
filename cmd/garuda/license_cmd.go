// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/myshra777-ai/garuda/internal/license"
	"github.com/spf13/cobra"
)

var licenseJSON bool

var licenseCmd = &cobra.Command{
	Use:   "license",
	Short: "Manage the access key that unlocks Garuda Teams and Garuda Harness",
	Long: `Garuda Teams and Garuda Harness are unlocked with an access key issued by
Garuda. A key names the products it unlocks and expires on a fixed date.
Request one at contact@getgaruda.in.

The key is stored in ~/.garuda/license.key, or can be set with the
GARUDA_LICENSE environment variable, which takes precedence.`,
}

var licenseStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show which products the access key unlocks and when it expires",
	RunE: func(cmd *cobra.Command, args []string) error {
		st := license.Current(time.Now())
		return printLicenseStatus(cmd.OutOrStdout(), st)
	},
}

var licenseActivateCmd = &cobra.Command{
	Use:   "activate <key | ->",
	Short: "Check an access key and store it (use - to read it from standard input)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		key := args[0]
		if key == "-" {
			line, err := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
			if err != nil && !errors.Is(err, io.EOF) {
				return err
			}
			key = strings.TrimSpace(line)
		}
		if os.Getenv(license.EnvVar) != "" {
			fmt.Fprintln(cmd.ErrOrStderr(), "Note: GARUDA_LICENSE is set and overrides the stored key until you unset it.")
		}
		st, err := license.Activate(key, time.Now())
		if err != nil {
			return fmt.Errorf("access key not activated: %w", err)
		}
		return printLicenseStatus(cmd.OutOrStdout(), st)
	},
}

var licenseRemoveCmd = &cobra.Command{
	Use:   "remove",
	Short: "Delete the stored access key",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := license.Remove(); err != nil {
			return err
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Access key removed.")
		if os.Getenv(license.EnvVar) != "" {
			fmt.Fprintln(cmd.OutOrStdout(), "GARUDA_LICENSE is still set in this shell.")
		}
		return nil
	},
}

func printLicenseStatus(w io.Writer, st license.Status) error {
	if licenseJSON {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(st)
	}
	switch st.State {
	case "none":
		fmt.Fprintln(w, "No access key. Garuda Teams and Garuda Harness are locked.")
		fmt.Fprintln(w, "Request a key at contact@getgaruda.in, then run: garuda license activate -")
		return nil
	case "active":
		fmt.Fprintf(w, "Active: unlocks %s\n", productNames(st.Products))
	case "expired":
		fmt.Fprintln(w, "Expired: Garuda Teams and Garuda Harness are locked again.")
	default:
		fmt.Fprintf(w, "Not valid: %s\n", st.Message)
		return nil
	}
	if st.Licensee != "" {
		fmt.Fprintf(w, "Issued to: %s\n", st.Licensee)
	}
	if st.Seats > 0 {
		fmt.Fprintf(w, "Seats:     %d\n", st.Seats)
	}
	if st.ExpiresAt != "" {
		if t, err := time.Parse(time.RFC3339, st.ExpiresAt); err == nil {
			left := ""
			if st.State == "active" {
				left = fmt.Sprintf(" (%d days left)", st.DaysLeft)
			}
			fmt.Fprintf(w, "Expires:   %s%s\n", t.Local().Format("2 Jan 2006 15:04 MST"), left)
		}
	}
	return nil
}

func productNames(ps []string) string {
	var out []string
	for _, p := range ps {
		switch p {
		case license.ProductTeams:
			out = append(out, "Garuda Teams")
		case license.ProductHarness:
			out = append(out, "Garuda Harness")
		}
	}
	return strings.Join(out, " and ")
}

func init() {
	licenseCmd.PersistentFlags().BoolVar(&licenseJSON, "json", false, "print the status as JSON")
	licenseCmd.AddCommand(licenseStatusCmd, licenseActivateCmd, licenseRemoveCmd)
	rootCmd.AddCommand(licenseCmd)
}
