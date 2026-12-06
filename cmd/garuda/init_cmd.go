// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/myshra777-ai/garuda/internal/auth"
	"github.com/myshra777-ai/garuda/internal/config"
	"github.com/myshra777-ai/garuda/internal/store"
	"github.com/myshra777-ai/garuda/internal/talon"
	"github.com/myshra777-ai/garuda/internal/tenant"
	"github.com/spf13/cobra"
)

var (
	initEmailFlag     string
	initPasswordFlag  string
	initWorkspaceFlag string
	initTargetFlag    string
	initSkipScanFlag  bool
	initTemplateFlag  string
	initWizardFlag    bool
	initDefaultsFlag  bool
)

func resolveGoBinary() string {
	if p, err := exec.LookPath("go" + exeSuffix()); err == nil && p != "" {
		return p
	}
	if home, err := os.UserHomeDir(); err == nil {
		portable := filepath.Join(home, ".garuda", "toolchain", "go", "bin", "go"+exeSuffix())
		if _, err := os.Stat(portable); err == nil {
			return portable
		}
	}
	return "go" + exeSuffix()
}

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

func resolveClaudeDesktopConfigPath(homeDir string) string {
	switch runtime.GOOS {
	case "windows":
		if appData := os.Getenv("APPDATA"); appData != "" {
			return filepath.Join(appData, "Claude", "claude_desktop_config.json")
		}
		return filepath.Join(homeDir, "AppData", "Roaming", "Claude", "claude_desktop_config.json")
	case "darwin":
		return filepath.Join(homeDir, "Library", "Application Support", "Claude", "claude_desktop_config.json")
	default:
		return filepath.Join(homeDir, ".config", "Claude", "claude_desktop_config.json")
	}
}

// resolveSmartEmail discovers the developer's email from flags, env, git config, or OS user.
func resolveSmartEmail(flagVal string) string {
	if v := strings.TrimSpace(flagVal); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("GARUDA_EMAIL")); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("GARUDA_OWNER_EMAIL")); v != "" {
		return v
	}
	if out, err := exec.Command("git", "config", "user.email").Output(); err == nil {
		if email := strings.TrimSpace(string(out)); email != "" && strings.Contains(email, "@") {
			return email
		}
	}
	for _, envKey := range []string{"USER", "USERNAME", "LOGNAME"} {
		if u := strings.TrimSpace(os.Getenv(envKey)); u != "" {
			clean := strings.ReplaceAll(strings.ToLower(u), " ", ".")
			return clean + "@garuda.local"
		}
	}
	return "admin@garuda.local"
}

// resolveSmartWorkspace discovers the workspace name from flags, env, existing DB state, or target directory.
func resolveSmartWorkspace(ctx context.Context, pool *pgxpool.Pool, flagVal, targetPath string) string {
	if v := strings.TrimSpace(flagVal); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("GARUDA_WORKSPACE")); v != "" {
		return v
	}
	if pool != nil {
		var existing string
		err := pool.QueryRow(ctx, `
			SELECT name FROM workspaces
			 WHERE tenant_id = $1 AND name != 'default'
			 ORDER BY updated_at DESC LIMIT 1
		`, tenant.CanonicalID).Scan(&existing)
		if err == nil && existing != "" {
			return existing
		}
	}
	if abs, err := filepath.Abs(targetPath); err == nil {
		base := filepath.Base(abs)
		if base != "" && base != "." && base != "/" && base != `\` {
			return base
		}
	}
	return "default"
}

var initCmd = &cobra.Command{
	Use:   "init [target_repo_path]",
	Short: "Initialize Garuda in 1 command: start Postgres, run migrations, seed user & workspace, configure Active MCP & Talon Harness, and index code",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := context.Background()
		config.LoadDotEnv()

		fmt.Println("🦅 Initializing Garuda Epistemic Intelligence Engine + Garuda Talon Active Harness...")

		targetPath := initTargetFlag
		if len(args) > 0 && args[0] != "" {
			targetPath = args[0]
		}

		if initWizardFlag {
			if err := runInteractiveArchitectureWizard(targetPath, initDefaultsFlag); err != nil {
				return err
			}
		}
		if initTemplateFlag != "" {
			installed, tErr := InstallStarterTemplates(targetPath, initTemplateFlag)
			if tErr != nil {
				return tErr
			}
			fmt.Printf("  ✓ Installed %d starter policy template(s) for %q into policies/\n", len(installed), initTemplateFlag)
		}

		// 1. Resolve & Ensure PostgreSQL is running (Docker or Portable User-Space Cluster)
		dbURL := config.ResolveDBURL()
		if !isPostgresReachable(ctx, dbURL) {
			fmt.Println("  ⏳ PostgreSQL not yet reachable — starting local or Docker PostgreSQL instance...")
			ensureLocalOrDockerPostgres()
		}

		pool, err := pgxpool.New(ctx, dbURL)
		if err != nil {
			return fmt.Errorf("could not configure PostgreSQL pool (%s): %w", dbURL, err)
		}
		defer pool.Close()
		var pingErr error
		for attempt := 0; attempt < 15; attempt++ {
			pCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			pingErr = pool.Ping(pCtx)
			cancel()
			if pingErr == nil {
				break
			}
			time.Sleep(500 * time.Millisecond)
		}
		if pingErr != nil {
			return fmt.Errorf("could not connect to PostgreSQL on %s: %w (run ./setup.sh or .\\setup.ps1 to provision PostgreSQL)", dbURL, pingErr)
		}
		fmt.Println("  ✓ PostgreSQL connection verified")

		// 2. Run Idempotent Database Migrations
		if err := store.Migrate(dbURL, "migrations"); err != nil {
			return fmt.Errorf("database migration failed: %w", err)
		}
		fmt.Println("  ✓ Database schema & migrations verified (100% up-to-date)")

		// 3. Dynamically Resolve Workspace Name, Email & Persist .env
		workspaceName := resolveSmartWorkspace(ctx, pool, initWorkspaceFlag, targetPath)
		email := resolveSmartEmail(initEmailFlag)
		password := initPasswordFlag
		if password == "" {
			password = os.Getenv("GARUDA_PASSWORD")
		}
		if password == "" {
			gen, genErr := generateInitPassword()
			if genErr != nil {
				return fmt.Errorf("could not generate owner password: %w", genErr)
			}
			password = gen
			fmt.Println("  ! No --password/GARUDA_PASSWORD given; generated owner password for bootstrap (value not shown). Set GARUDA_PASSWORD or use --password to provide one explicitly.")
		}
		port := os.Getenv("PORT")
		if port == "" {
			port = "8080"
		}
		controlToken := os.Getenv("GARUDA_CONTROL_TOKEN")
		if controlToken == "" {
			gen, genErr := generateControlToken()
			if genErr != nil {
				return fmt.Errorf("could not generate control token: %w", genErr)
			}
			controlToken = gen
		}

		_ = config.UpsertDotEnv(map[string]string{
			"DATABASE_URL":         dbURL,
			"CONTROL_DATABASE_URL": dbURL,
			"GARUDA_CONTROL_TOKEN": controlToken,
			"GARUDA_WORKSPACE":     workspaceName,
			"GARUDA_TALON_ENFORCE": "true",
			"PORT":                 port,
		})
		// Ensure JWT keys are generated and persisted in .env
		_, _ = auth.NewJWTConfig("garuda", "garuda-api", 15*time.Minute)
		fmt.Println("  ✓ Persisted environment configuration to .env")

		// 4. Seed Canonical Tenant & Workspace
		tenantID := getTenantID()
		pgStore, err := store.NewPostgresStore(dbURL)
		if err != nil {
			return fmt.Errorf("failed to open store: %w", err)
		}
		defer pgStore.Close()

		ws, err := pgStore.CreateWorkspace(ctx, tenantID.String(), workspaceName, "Initialized via garuda init")
		if err != nil && !errors.Is(err, store.ErrWorkspaceExists) {
			return fmt.Errorf("failed to seed workspace: %w", err)
		}
		fmt.Printf("  ✓ Workspace ready: %s (%s)\n", workspaceName, ws.ID.String())

		// 5. Seed Owner Account dynamically
		if email != "" && len(password) >= 8 {
			if hash, hErr := auth.HashPassword(password); hErr == nil {
				fullName := email
				if out, gErr := exec.Command("git", "config", "user.name").Output(); gErr == nil {
					if gn := strings.TrimSpace(string(out)); gn != "" {
						fullName = gn
					}
				} else if at := strings.IndexByte(email, '@'); at > 0 {
					fullName = email[:at]
				}
				user, _, sErr := pgStore.SignupUser(ctx, email, hash, fullName)
				var userID string
				if sErr == nil && user != nil {
					userID = user.ID
				} else if existing, gErr := pgStore.GetUserByEmail(ctx, email); gErr == nil && existing != nil {
					userID = existing.ID
				}
				if userID != "" {
					_, _ = pool.Exec(ctx, `
						INSERT INTO tenant_members (user_id, tenant_id, role, created_at)
						VALUES ($1, $2, 'owner', NOW())
						ON CONFLICT (user_id, tenant_id) DO NOTHING
					`, userID, tenant.CanonicalID)
					_, _ = pool.Exec(ctx, `
						INSERT INTO workspace_members (user_id, workspace_id, role, created_at)
						SELECT $1, w.id, 'owner', NOW()
						  FROM workspaces w
						 WHERE w.tenant_id = $2
						ON CONFLICT (user_id, workspace_id) DO NOTHING
					`, userID, tenant.CanonicalID)
					fmt.Printf("  ✓ Account provisioned & linked to all workspaces: %s\n", email)
				}
			}
		}

		// 6. Ensure bin/garuda-mcp, bin/garuda-api, and bin/garuda-talon are built (with .exe on Windows)
		ext := exeSuffix()
		selfPath, err := os.Executable()
		if err != nil {
			wd, _ := os.Getwd()
			selfPath = filepath.Join(wd, "bin", "garuda"+ext)
		}
		binDir := filepath.Dir(selfPath)
		mcpPath := filepath.Join(binDir, "garuda-mcp"+ext)
		if _, statErr := os.Stat(mcpPath); statErr != nil {
			fmt.Printf("  🔨 Building %s...\n", mcpPath)
			_ = exec.Command(resolveGoBinary(), "build", "-o", mcpPath, "./cmd/garuda-mcp").Run()
		}
		apiPath := filepath.Join(binDir, "garuda-api"+ext)
		if _, statErr := os.Stat(apiPath); statErr != nil {
			fmt.Printf("  🔨 Building %s...\n", apiPath)
			_ = exec.Command(resolveGoBinary(), "build", "-o", apiPath, "./cmd/garuda-api").Run()
		}
		talonBinPath := filepath.Join(binDir, "garuda-talon"+ext)
		if _, statErr := os.Stat(talonBinPath); statErr != nil {
			fmt.Printf("  🔨 Building %s...\n", talonBinPath)
			_ = exec.Command(resolveGoBinary(), "build", "-o", talonBinPath, "./cmd/garuda-talon").Run()
		}

		// 7. Auto-Configure Claude Desktop MCP across Windows, macOS, and Linux
		absTarget, _ := filepath.Abs(targetPath)
		if absTarget == "" {
			absTarget, _ = os.Getwd()
		}
		mcpEnv := map[string]string{
			"DATABASE_URL":         dbURL,
			"GARUDA_WORKSPACE":     workspaceName,
			"GARUDA_TALON_ENFORCE": "true",
			"GARUDA_REPO_ROOT":     absTarget,
		}
		homeDir, _ := os.UserHomeDir()
		claudeConfigPath := resolveClaudeDesktopConfigPath(homeDir)
		_ = os.MkdirAll(filepath.Dir(claudeConfigPath), 0755)
		var existingClaude map[string]interface{}
		if claudeBytes, err := os.ReadFile(claudeConfigPath); err == nil {
			_ = json.Unmarshal(claudeBytes, &existingClaude)
		}
		if existingClaude == nil {
			existingClaude = make(map[string]interface{})
		}
		servers, ok := existingClaude["mcpServers"].(map[string]interface{})
		if !ok {
			servers = make(map[string]interface{})
		}
		servers["garuda"] = map[string]interface{}{
			"command": mcpPath,
			"env":     mcpEnv,
		}
		existingClaude["mcpServers"] = servers
		claudeOut, _ := json.MarshalIndent(existingClaude, "", "  ")
		_ = os.WriteFile(claudeConfigPath, claudeOut, 0644)
		fmt.Printf("  ✓ Configured Claude Desktop MCP (%s)\n", claudeConfigPath)

		// 8. Compile & Install Garuda Talon Active Enforcement first so the
		// subsequent AST build receipt seals the final worktree without drift.
		policyDir := filepath.Join(absTarget, "policies")
		contract, _ := talon.CompileContract(ctx, pool, tenantID, ws.ID, workspaceName, policyDir)
		if talonSummary, tErr := talon.InstallHooks(absTarget, selfPath, mcpPath, dbURL, workspaceName, contract); tErr == nil {
			fmt.Printf("  ✓ Installed Garuda Talon Active Contract (%s)\n", talonSummary.ContractPath)
			fmt.Printf("  ✓ Installed Active Cursor Rule (%s) & MCP (%s)\n", talonSummary.CursorRulePath, talonSummary.CursorMCPPath)
			fmt.Printf("  ✓ Installed Claude Code Active Hooks (%s) & CLAUDE.md / AGENTS.md\n", talonSummary.ClaudeSettings)
		}

		// 9. Optional initial repository analysis (after hook/contract installation)
		if !initSkipScanFlag && targetPath != "" {
			fmt.Printf("\n🔍 Performing AST & call-graph scan on '%s'...\n", targetPath)
			rootCmd.SetArgs([]string{"analyze", targetPath, "--workspace", workspaceName, "--save"})
			if err := rootCmd.Execute(); err != nil {
				return fmt.Errorf("initial analysis failed: %w", err)
			}
		}

		fmt.Println("\n══════════════════════════════════════════════════════════════════")
		fmt.Printf("🎉 Garuda %s + Garuda Talon Active Harness Initialized!\n", resolveRuntimeVersion())
		fmt.Println("══════════════════════════════════════════════════════════════════")
		fmt.Printf("  • Platform:           %s/%s\n", runtime.GOOS, runtime.GOARCH)
		fmt.Printf("  • Active Workspace:   %s\n", workspaceName)
		fmt.Printf("  • Owner Login:        %s\n", email)
		fmt.Printf("  • Health & Doctor:    %s doctor\n", selfPath)
		fmt.Printf("  • Talon Guard CLI:    %s talon guard --workspace %s\n", selfPath, workspaceName)
		fmt.Printf("  • Diff Check CLI:     %s check --diff HEAD --project %s --policy policies --save\n", selfPath, workspaceName)
		fmt.Println("══════════════════════════════════════════════════════════════════")
		return nil
	},
}

func isPostgresReachable(ctx context.Context, dbURL string) bool {
	cCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	pool, err := pgxpool.New(cCtx, dbURL)
	if err != nil {
		return false
	}
	defer pool.Close()
	return pool.Ping(cCtx) == nil
}

func findPostgresBinDir(homeDir string) string {
	ext := exeSuffix()
	candidates := []string{
		filepath.Join(homeDir, ".garuda", "runtime", "postgres", "bin"),
		filepath.Join(homeDir, ".garuda", "runtime", "postgres", "pgsql", "bin"),
		"/opt/homebrew/opt/postgresql@17/bin",
		"/opt/homebrew/opt/postgresql@16/bin",
		"/opt/homebrew/opt/postgresql@15/bin",
		"/opt/homebrew/opt/postgresql/bin",
		"/usr/local/opt/postgresql@17/bin",
		"/usr/local/opt/postgresql@16/bin",
		"/usr/local/opt/postgresql@15/bin",
		"/usr/local/opt/postgresql/bin",
		"/Applications/Postgres.app/Contents/Versions/latest/bin",
		"/usr/lib/postgresql/17/bin",
		"/usr/lib/postgresql/16/bin",
		"/usr/lib/postgresql/15/bin",
		"/usr/lib/postgresql/14/bin",
	}
	for _, pattern := range []string{
		"/opt/homebrew/Cellar/postgresql*/*/bin",
		"/usr/local/Cellar/postgresql*/*/bin",
		"/Library/PostgreSQL/*/bin",
		"/usr/lib/postgresql/*/bin",
	} {
		if matches, err := filepath.Glob(pattern); err == nil {
			candidates = append(candidates, matches...)
		}
	}
	for _, dir := range candidates {
		if _, err := os.Stat(filepath.Join(dir, "pg_ctl"+ext)); err == nil {
			return dir
		}
	}
	if p, err := exec.LookPath("pg_ctl" + ext); err == nil && p != "" {
		return filepath.Dir(p)
	}
	return ""
}

func ensureLocalOrDockerPostgres() {
	homeDir, _ := os.UserHomeDir()
	ext := exeSuffix()
	pgBinDir := findPostgresBinDir(homeDir)
	pgDataDir := filepath.Join(homeDir, ".garuda", "data", "pg")
	pgRunDir := filepath.Join(homeDir, ".garuda", "data", "run")
	pgLog := filepath.Join(homeDir, ".garuda", "data", "postgres.log")
	_ = os.MkdirAll(pgRunDir, 0700)

	// 1. Try portable / user-space cluster in ~/.garuda/data/pg first
	if pgBinDir != "" {
		initdbBin := filepath.Join(pgBinDir, "initdb"+ext)
		pgCtlBin := filepath.Join(pgBinDir, "pg_ctl"+ext)
		pgIsReadyBin := filepath.Join(pgBinDir, "pg_isready"+ext)
		psqlBin := filepath.Join(pgBinDir, "psql"+ext)
		createdbBin := filepath.Join(pgBinDir, "createdb"+ext)

		if _, err := os.Stat(filepath.Join(pgDataDir, "PG_VERSION")); err != nil {
			_ = os.RemoveAll(pgDataDir)
			_ = os.MkdirAll(pgDataDir, 0700)
			cmd := exec.Command(initdbBin, "-D", pgDataDir, "-U", "test", "-A", "trust", "-E", "UTF8", "--no-locale")
			cmd.Env = append(os.Environ(), "LC_ALL=C", "LANG=C")
			if cmd.Run() != nil {
				cmd2 := exec.Command(initdbBin, "-D", pgDataDir, "-A", "trust", "-E", "UTF8", "--no-locale")
				cmd2.Env = append(os.Environ(), "LC_ALL=C", "LANG=C")
				_ = cmd2.Run()
			}
			// Ensure postgresql.conf binds explicitly to 127.0.0.1:5433
			confPath := filepath.Join(pgDataDir, "postgresql.conf")
			if f, fErr := os.OpenFile(confPath, os.O_APPEND|os.O_WRONLY, 0600); fErr == nil {
				_, _ = fmt.Fprintf(f, "\nlisten_addresses = '127.0.0.1'\nport = 5433\nmax_connections = 100\n")
				if runtime.GOOS != "windows" {
					_, _ = fmt.Fprintf(f, "unix_socket_directories = '%s'\n", pgRunDir)
				}
				_ = f.Close()
			}
		}

		// Ensure pg_hba.conf allows trust authentication on 127.0.0.1/32 and ::1/128
		hbaPath := filepath.Join(pgDataDir, "pg_hba.conf")
		if hbaBytes, hErr := os.ReadFile(hbaPath); hErr == nil {
			if !strings.Contains(string(hbaBytes), "garuda-trust-rule") {
				hbaRule := "# garuda-trust-rule\nlocal all all trust\nhost all all 127.0.0.1/32 trust\nhost all all ::1/128 trust\n"
				_ = os.WriteFile(hbaPath, []byte(hbaRule+string(hbaBytes)), 0600)
			}
		}

		if _, err := os.Stat(filepath.Join(pgDataDir, "PG_VERSION")); err == nil {
			if conn, cErr := net.DialTimeout("tcp", "127.0.0.1:5433", 400*time.Millisecond); cErr != nil {
				_ = os.Remove(filepath.Join(pgDataDir, "postmaster.pid"))
				if runtime.GOOS != "windows" {
					_ = os.Remove(filepath.Join(pgRunDir, ".s.PGSQL.5433.lock"))
				}
				opts := "-h 127.0.0.1 -p 5433"
				if runtime.GOOS != "windows" {
					opts = fmt.Sprintf("-h 127.0.0.1 -p 5433 -k %s", pgRunDir)
				}
				startCmd := exec.Command(pgCtlBin, "-D", pgDataDir, "-l", pgLog, "-o", opts, "start")
				startCmd.Env = append(os.Environ(), "LC_ALL=C", "LANG=C")
				_ = startCmd.Run()
			} else {
				_ = conn.Close()
				_ = exec.Command(pgCtlBin, "-D", pgDataDir, "reload").Run()
			}

			// Wait for pg_isready (not just raw TCP socket) so Postgres finishes WAL recovery before queries run
			for i := 0; i < 30; i++ {
				if _, stErr := os.Stat(pgIsReadyBin); stErr == nil {
					if exec.Command(pgIsReadyBin, "-h", "127.0.0.1", "-p", "5433").Run() == nil {
						break
					}
				} else if conn, cErr := net.DialTimeout("tcp", "127.0.0.1:5433", 400*time.Millisecond); cErr == nil {
					_ = conn.Close()
					break
				}
				time.Sleep(300 * time.Millisecond)
			}

			// Provision role 'test' and database 'garuda_test' across all possible bootstrap superusers
			osUser := os.Getenv("USER")
			if osUser == "" {
				osUser = os.Getenv("USERNAME")
			}
			for _, u := range []string{"test", osUser, "postgres"} {
				if u == "" {
					continue
				}
				_ = exec.Command(psqlBin, "-h", "127.0.0.1", "-p", "5433", "-U", u, "-d", "postgres", "-c", "CREATE ROLE test WITH SUPERUSER LOGIN PASSWORD 'test';").Run()
				_ = exec.Command(psqlBin, "-h", "127.0.0.1", "-p", "5433", "-U", u, "-d", "postgres", "-c", "ALTER ROLE test WITH SUPERUSER LOGIN PASSWORD 'test';").Run()
				_ = exec.Command(createdbBin, "-h", "127.0.0.1", "-p", "5433", "-U", u, "-O", "test", "garuda_test").Run()
			}
			if runtime.GOOS != "windows" {
				_ = exec.Command(psqlBin, "-h", pgRunDir, "-p", "5433", "-d", "postgres", "-c", "CREATE ROLE test WITH SUPERUSER LOGIN PASSWORD 'test';").Run()
				_ = exec.Command(createdbBin, "-h", pgRunDir, "-p", "5433", "-O", "test", "garuda_test").Run()
			}
		}
	}

	if isPostgresReachable(context.Background(), config.ResolveDBURL()) {
		return
	}

	// 2. Try Docker container garuda-postgres if local cluster is not reachable
	if err := exec.Command("docker", "start", "garuda-postgres").Run(); err != nil {
		_ = exec.Command(
			"docker", "run", "-d",
			"--name", "garuda-postgres",
			"-e", "POSTGRES_USER=test",
			"-e", "POSTGRES_PASSWORD=test",
			"-e", "POSTGRES_DB=garuda_test",
			"-p", "127.0.0.1:5433:5432",
			"postgres:16-alpine",
		).Run()
	}
	for i := 0; i < 30; i++ {
		if isPostgresReachable(context.Background(), config.ResolveDBURL()) {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func init() {
	initCmd.Flags().StringVar(&initEmailFlag, "email", "", "Owner email to provision (auto-detected from git config if omitted)")
	initCmd.Flags().StringVar(&initPasswordFlag, "password", "", "Owner password to provision, at least 8 characters (defaults to GARUDA_PASSWORD; otherwise a random password is generated and not displayed, so set one to be able to log in)")
	initCmd.Flags().StringVar(&initWorkspaceFlag, "workspace", "", "Workspace name to initialize (auto-detected if omitted)")
	initCmd.Flags().StringVar(&initTargetFlag, "target", ".", "Repository path to index")
	initCmd.Flags().BoolVar(&initSkipScanFlag, "skip-scan", false, "Skip initial repository AST scan")
	initCmd.Flags().StringVar(&initTemplateFlag, "template", "", "Starter policy template to install (hexagonal, layered, microservices, no-circular-imports, financial, zero-trust-auth, ai-agent-safety, pii-gdpr-hipaa, idempotent-mutations, all)")
	initCmd.Flags().BoolVarP(&initWizardFlag, "wizard", "i", false, "Run the interactive 5-question architecture & agent governance wizard")
	initCmd.Flags().BoolVar(&initDefaultsFlag, "defaults", false, "Use auto-detected defaults when running --wizard non-interactively")
	rootCmd.AddCommand(initCmd)
}
