// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/myshra777-ai/garuda/internal/config"
	"github.com/myshra777-ai/garuda/internal/store"
	"github.com/myshra777-ai/garuda/internal/talon"
	"github.com/spf13/cobra"
)

var (
	doctorFixFlag  bool
	doctorJSONFlag bool
)

// DoctorCheck represents a single diagnostic check executed by `garuda doctor`.
type DoctorCheck struct {
	Name        string `json:"name"`
	Status      string `json:"status"` // PASS | WARN | FAIL | FIXED
	Detail      string `json:"detail"`
	Remediation string `json:"remediation,omitempty"`
}

// DoctorReport is the full diagnostic report emitted by `garuda doctor`.
type DoctorReport struct {
	Platform  string        `json:"platform"`
	Workspace string        `json:"workspace"`
	Healthy   bool          `json:"healthy"`
	Checks    []DoctorCheck `json:"checks"`
}

var doctorCmd = &cobra.Command{
	Use:   "doctor",
	Short: "Diagnose and auto-repair Garuda installation, PostgreSQL, binaries, MCP config, and Talon hooks across Windows, macOS, Linux, Chromebook & Android",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := context.Background()
		config.LoadDotEnv()

		ext := exeSuffix()
		wd, _ := os.Getwd()
		selfPath, err := os.Executable()
		if err != nil {
			selfPath = filepath.Join(wd, "bin", "garuda"+ext)
		}
		binDir := filepath.Dir(selfPath)

		wsName := getWorkspaceName()
		if wsName == "" {
			wsName = filepath.Base(wd)
		}
		dbURL := config.ResolveDBURL()
		apiAddr := config.ResolveAPIAddr()

		report := DoctorReport{
			Platform:  fmt.Sprintf("%s/%s", runtime.GOOS, runtime.GOARCH),
			Workspace: wsName,
			Healthy:   true,
		}

		// 1. OS & Environment Check
		envDetail := fmt.Sprintf("OS=%s ARCH=%s", runtime.GOOS, runtime.GOARCH)
		if os.Getenv("TERMUX_VERSION") != "" || strings.HasPrefix(os.Getenv("PREFIX"), "/data/data/com.termux") {
			envDetail += " (Android Termux detected)"
		} else if _, err := os.Stat("/dev/.cros_milestone"); err == nil {
			envDetail += " (Chromebook / ChromiumOS Crostini detected)"
		}
		report.Checks = append(report.Checks, DoctorCheck{
			Name:   "Platform & Runtime Environment",
			Status: "PASS",
			Detail: envDetail,
		})

		// 2. .env Configuration Check
		if _, err := os.Stat(".env"); err != nil {
			if doctorFixFlag {
				envVals := map[string]string{
					"DATABASE_URL":         dbURL,
					"CONTROL_DATABASE_URL": dbURL,
					"GARUDA_WORKSPACE":     wsName,
					"GARUDA_TALON_ENFORCE": "true",
					"PORT":                 "8080",
				}
				if tok, tokErr := generateControlToken(); tokErr == nil {
					envVals["GARUDA_CONTROL_TOKEN"] = tok
				}
				_ = config.UpsertDotEnv(envVals)
				report.Checks = append(report.Checks, DoctorCheck{
					Name:   "Environment File (.env)",
					Status: "FIXED",
					Detail: "Created .env with default PostgreSQL and Talon settings",
				})
			} else {
				report.Healthy = false
				report.Checks = append(report.Checks, DoctorCheck{
					Name:        "Environment File (.env)",
					Status:      "WARN",
					Detail:      ".env file not found in current directory",
					Remediation: "Run `garuda doctor --fix` or `garuda init` to generate .env automatically.",
				})
			}
		} else {
			report.Checks = append(report.Checks, DoctorCheck{
				Name:   "Environment File (.env)",
				Status: "PASS",
				Detail: fmt.Sprintf("Loaded .env (GARUDA_WORKSPACE=%s, GARUDA_TALON_ENFORCE=%s)", wsName, os.Getenv("GARUDA_TALON_ENFORCE")),
			})
		}

		// 3. PostgreSQL Reachability & Schema Migrations
		if !isPostgresReachable(ctx, dbURL) && doctorFixFlag {
			ensureLocalOrDockerPostgres()
		}
		if isPostgresReachable(ctx, dbURL) {
			migErr := store.Migrate(dbURL, "migrations")
			if migErr == nil {
				report.Checks = append(report.Checks, DoctorCheck{
					Name:   "PostgreSQL Database & Migrations",
					Status: "PASS",
					Detail: "PostgreSQL reachable and all schema migrations verified",
				})
			} else {
				report.Healthy = false
				report.Checks = append(report.Checks, DoctorCheck{
					Name:        "PostgreSQL Database & Migrations",
					Status:      "FAIL",
					Detail:      fmt.Sprintf("Connected to PostgreSQL, but migration failed: %v", migErr),
					Remediation: "Run from the Garuda repository root or check migrations/ directory.",
				})
			}
		} else {
			report.Healthy = false
			remedy := "Run `./setup.sh` (macOS/Linux/Chromebook/Android) or `.\\setup.ps1` (Windows PowerShell) to auto-provision PostgreSQL."
			report.Checks = append(report.Checks, DoctorCheck{
				Name:        "PostgreSQL Database & Migrations",
				Status:      "FAIL",
				Detail:      fmt.Sprintf("Cannot reach PostgreSQL at %s", dbURL),
				Remediation: remedy,
			})
		}

		// 4. Core Binaries Check (garuda, garuda-api, garuda-mcp, garuda-talon)
		bins := []string{"garuda" + ext, "garuda-api" + ext, "garuda-mcp" + ext, "garuda-talon" + ext}
		var missingBins []string
		for _, b := range bins {
			p := filepath.Join(binDir, b)
			if _, err := os.Stat(p); err != nil {
				if doctorFixFlag {
					pkg := "./cmd/" + strings.TrimSuffix(b, ext)
					_ = exec.Command(resolveGoBinary(), "build", "-o", p, pkg).Run()
				}
				if _, err2 := os.Stat(p); err2 != nil {
					missingBins = append(missingBins, b)
				}
			}
		}
		if len(missingBins) == 0 {
			report.Checks = append(report.Checks, DoctorCheck{
				Name:   "Garuda Binaries (CLI, API, MCP, Talon)",
				Status: "PASS",
				Detail: fmt.Sprintf("All 4 binaries present in %s", binDir),
			})
		} else {
			report.Healthy = false
			report.Checks = append(report.Checks, DoctorCheck{
				Name:        "Garuda Binaries (CLI, API, MCP, Talon)",
				Status:      "WARN",
				Detail:      fmt.Sprintf("Missing binaries in %s: %s", binDir, strings.Join(missingBins, ", ")),
				Remediation: "Run `garuda doctor --fix`, `./setup.sh`, or `.\\setup.ps1` to build all binaries.",
			})
		}

		// 5. Garuda Talon Active Contract & Hooks
		contractPath := filepath.Join(wd, ".garuda", "TALON_CONTRACT.md")
		cursorMCPPath := filepath.Join(wd, ".cursor", "mcp.json")
		_, cErr := os.Stat(contractPath)
		_, mErr := os.Stat(cursorMCPPath)
		if (cErr != nil || mErr != nil) && doctorFixFlag && isPostgresReachable(ctx, dbURL) {
			if st, sErr := store.NewPostgresStore(dbURL); sErr == nil {
				tenantID := getTenantID()
				wsID, _ := store.ResolveWorkspaceID(ctx, st.Pool(), tenantID, wsName)
				contract, _ := talon.CompileContract(ctx, st.Pool(), tenantID, wsID, wsName, filepath.Join(wd, "policies"))
				mcpPath := filepath.Join(binDir, "garuda-mcp"+ext)
				_, _ = talon.InstallHooks(wd, selfPath, mcpPath, dbURL, wsName, contract)
				st.Close()
				_, cErr = os.Stat(contractPath)
				_, mErr = os.Stat(cursorMCPPath)
			}
		}
		homeDir, _ := os.UserHomeDir()
		hooksCheck := inspectTalonHooks(wd)
		report.Checks = append(report.Checks, hooksCheck)
		if hooksCheck.Status == "FAIL" {
			report.Healthy = false
		}
		clientCheck, clientHealthy := inspectMCPClients(wd, homeDir)
		report.Checks = append(report.Checks, clientCheck)
		if !clientHealthy {
			report.Healthy = false
		}

		// 6. API Gateway Live Reachability
		client := &http.Client{Timeout: 2 * time.Second}
		if resp, err := client.Get(apiAddr + "/health"); err == nil && resp.StatusCode == http.StatusOK {
			_ = resp.Body.Close()
			report.Checks = append(report.Checks, DoctorCheck{
				Name:   "Garuda API & Software Intelligence Dashboard",
				Status: "PASS",
				Detail: fmt.Sprintf("Online at %s/dashboard (PWA enabled for Chromium/Android/Desktop)", apiAddr),
			})
		} else {
			report.Checks = append(report.Checks, DoctorCheck{
				Name:        "Garuda API & Software Intelligence Dashboard",
				Status:      "WARN",
				Detail:      fmt.Sprintf("Gateway not currently listening on %s", apiAddr),
				Remediation: fmt.Sprintf("Start with `%s` (or run `./setup.sh` / `.\\setup.ps1`).", filepath.Join(binDir, "garuda-api"+ext)),
			})
		}

		if doctorJSONFlag {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(report)
		}

		fmt.Println("╔═══════════════════════════════════════════════════════════════════╗")
		fmt.Println("║               🦅 GARUDA SYSTEM DOCTOR & DIAGNOSTICS               ║")
		fmt.Println("╚═══════════════════════════════════════════════════════════════════╝")
		fmt.Printf("  Platform:  %s  |  Workspace: %s\n\n", report.Platform, report.Workspace)
		for _, chk := range report.Checks {
			icon := "✓"
			if chk.Status == "WARN" {
				icon = "⚠"
			} else if chk.Status == "FAIL" {
				icon = "✗"
			} else if chk.Status == "FIXED" {
				icon = "🔧"
			}
			fmt.Printf("  %s [%s] %s\n", icon, chk.Status, chk.Name)
			fmt.Printf("      %s\n", chk.Detail)
			if chk.Remediation != "" {
				fmt.Printf("      → Fix: %s\n", chk.Remediation)
			}
		}
		fmt.Println("")
		if report.Healthy {
			fmt.Printf("🎉 All core systems healthy! Open %s/dashboard in your browser.\n", apiAddr)
		} else {
			fmt.Println("💡 Tip: Run `garuda doctor --fix` (or `./setup.sh` / `.\\setup.ps1`) to repair any warnings automatically.")
		}
		return nil
	},
}

func init() {
	doctorCmd.Flags().BoolVar(&doctorFixFlag, "fix", false, "Automatically repair missing .env, database, binaries, and Talon hooks")
	doctorCmd.Flags().BoolVar(&doctorJSONFlag, "json", false, "Emit diagnostic report as JSON")
	rootCmd.AddCommand(doctorCmd)
}

func inspectTalonHooks(wd string) DoctorCheck {
	candidates := []string{
		".garuda/TALON_CONTRACT.md",
		".cursor/mcp.json",
		".claude/settings.json",
		"CLAUDE.md",
		"AGENTS.md",
		".mcp.json",
	}
	var present []string
	var missing []string
	for _, rel := range candidates {
		if _, err := os.Stat(filepath.Join(wd, rel)); err == nil {
			present = append(present, rel)
		} else {
			missing = append(missing, rel)
		}
	}
	hasContract := fileExistsDoctor(filepath.Join(wd, ".garuda", "TALON_CONTRACT.md"))
	if hasContract && len(present) > 1 {
		detail := "Active repo hooks: " + strings.Join(present, ", ")
		if len(missing) > 0 {
			detail += " (not present: " + strings.Join(missing, ", ") + ")"
		}
		return DoctorCheck{
			Name:   "Garuda Talon Active Harness & MCP Hooks",
			Status: "PASS",
			Detail: detail,
		}
	}
	return DoctorCheck{
		Name:        "Garuda Talon Active Harness & MCP Hooks",
		Status:      "WARN",
		Detail:      "Talon contract or IDE MCP hooks not yet installed in this repository",
		Remediation: "Run `garuda talon init .` or `garuda doctor --fix` to install active agent hooks.",
	}
}

type mcpServerEntry struct {
	Command  string            `json:"command"`
	Args     []string          `json:"args"`
	Env      map[string]string `json:"env"`
	Disabled bool              `json:"disabled"`
}

func parseJSONMCPServers(path string) (map[string]mcpServerEntry, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var doc struct {
		MCPServers map[string]mcpServerEntry `json:"mcpServers"`
	}
	if json.Unmarshal(data, &doc) != nil {
		return nil, false
	}
	return doc.MCPServers, true
}

func findGarudaMCPServer(servers map[string]mcpServerEntry) (string, mcpServerEntry, bool) {
	if s, ok := servers["garuda"]; ok {
		return "garuda", s, true
	}
	for k, s := range servers {
		if strings.Contains(strings.ToLower(k), "garuda") || strings.Contains(strings.ToLower(s.Command), "garuda-mcp") {
			return k, s, true
		}
	}
	return "", mcpServerEntry{}, false
}

func hasPortableNamingProfile(s mcpServerEntry) bool {
	if strings.EqualFold(strings.TrimSpace(s.Env["GARUDA_MCP_TOOL_NAMING"]), "portable") {
		return true
	}
	for i, arg := range s.Args {
		if arg == "--tool-naming=portable" {
			return true
		}
		if arg == "--tool-naming" && i+1 < len(s.Args) && strings.EqualFold(strings.TrimSpace(s.Args[i+1]), "portable") {
			return true
		}
	}
	return false
}

func inspectMCPClients(wd, homeDir string) (DoctorCheck, bool) {
	var detected []string
	var issues []string
	healthy := true

	// Antigravity CLI (~/.gemini/config/mcp_config.json)
	if homeDir != "" {
		agyCfgPath := filepath.Join(homeDir, ".gemini", "config", "mcp_config.json")
		if servers, ok := parseJSONMCPServers(agyCfgPath); ok {
			if name, entry, found := findGarudaMCPServer(servers); found {
				if entry.Disabled {
					issues = append(issues, fmt.Sprintf("Antigravity (%s entry %q) is disabled", agyCfgPath, name))
				} else if !hasPortableNamingProfile(entry) {
					healthy = false
					issues = append(issues, fmt.Sprintf("Antigravity (%s entry %q) lacks portable tool naming (GARUDA_MCP_TOOL_NAMING=portable or --tool-naming portable)", agyCfgPath, name))
				} else {
					detected = append(detected, fmt.Sprintf("Antigravity (%s, profile=portable)", agyCfgPath))
				}
			} else {
				issues = append(issues, fmt.Sprintf("Antigravity config present (%s) without garuda MCP entry", agyCfgPath))
			}
		}

		// Codex (~/.codex/config.toml)
		codexPath := filepath.Join(homeDir, ".codex", "config.toml")
		if data, err := os.ReadFile(codexPath); err == nil {
			if strings.Contains(string(data), "[mcp_servers.garuda") {
				detected = append(detected, fmt.Sprintf("Codex (%s)", codexPath))
			}
		}

		// Claude Code user config (~/.claude.json)
		claudeUserPath := filepath.Join(homeDir, ".claude.json")
		if servers, ok := parseJSONMCPServers(claudeUserPath); ok {
			if _, entry, found := findGarudaMCPServer(servers); found && !entry.Disabled {
				detected = append(detected, fmt.Sprintf("Claude Code (%s)", claudeUserPath))
			}
		}

		// Cursor user config (~/.cursor/mcp.json)
		cursorUserPath := filepath.Join(homeDir, ".cursor", "mcp.json")
		if servers, ok := parseJSONMCPServers(cursorUserPath); ok {
			if _, entry, found := findGarudaMCPServer(servers); found && !entry.Disabled {
				detected = append(detected, fmt.Sprintf("Cursor (%s)", cursorUserPath))
			}
		}
	}

	// Repo-local Cursor (.cursor/mcp.json) and Claude (.mcp.json)
	for _, local := range []struct {
		label string
		rel   string
	}{
		{"Cursor (repo .cursor/mcp.json)", filepath.Join(".cursor", "mcp.json")},
		{"Claude Code (repo .mcp.json)", ".mcp.json"},
	} {
		if servers, ok := parseJSONMCPServers(filepath.Join(wd, local.rel)); ok {
			if _, entry, found := findGarudaMCPServer(servers); found && !entry.Disabled {
				detected = append(detected, local.label)
			}
		}
	}

	if len(issues) > 0 {
		detail := strings.Join(issues, "; ")
		if len(detected) > 0 {
			detail += "; also detected: " + strings.Join(detected, ", ")
		}
		return DoctorCheck{
			Name:        "MCP Client Configurations (Antigravity, Claude Code, Codex, Cursor)",
			Status:      "WARN",
			Detail:      detail,
			Remediation: "Configure Antigravity with GARUDA_MCP_TOOL_NAMING=portable (`agy mcp add ...`) and ensure client MCP configs point to a valid garuda-mcp binary.",
		}, healthy
	}
	if len(detected) > 0 {
		return DoctorCheck{
			Name:   "MCP Client Configurations (Antigravity, Claude Code, Codex, Cursor)",
			Status: "PASS",
			Detail: "Detected MCP clients: " + strings.Join(detected, ", "),
		}, true
	}
	return DoctorCheck{
		Name:        "MCP Client Configurations (Antigravity, Claude Code, Codex, Cursor)",
		Status:      "WARN",
		Detail:      "No Garuda MCP client configurations detected in ~/.gemini/config/mcp_config.json, ~/.codex/config.toml, ~/.claude.json, .mcp.json, or .cursor/mcp.json",
		Remediation: "Run `garuda talon init .` or `agy mcp add` to register Garuda MCP.",
	}, true
}

func fileExistsDoctor(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
