// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

// Package history implements Phase P11 (Change History):
//   - Bounded, incremental git commit window scanning
//   - Finding-introducer commit & date attribution verified against git blame
//   - Written-rule violation history & trend computation
//   - Decision extraction from commit messages and historical docs
//
// Author identity (name/email) is omitted by default unless IncludeAuthors is
// explicitly set to true.
package history

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultMaxCommits = 200
	HardMaxCommits    = 2000
)

// Options configures a bounded incremental git history scan.
type Options struct {
	RepoDir        string
	MaxCommits     int
	Skip           int    // optional offset for incremental pagination
	FullHistory    bool   // when true, scan all commits from commit #0 (or SinceCommit) to HEAD
	SinceCommit    string // optional incremental cursor (scans SinceCommit..HEAD)
	IncludeAuthors bool   // off by default
}

// CommitRecord represents one commit in the bounded history window.
type CommitRecord struct {
	SHA          string   `json:"sha"`
	ShortSHA     string   `json:"short_sha"`
	Date         string   `json:"date"` // RFC3339 UTC committer date
	Subject      string   `json:"subject"`
	Body         string   `json:"body,omitempty"`
	FilesTouched []string `json:"files_touched,omitempty"`
	AuthorName   string   `json:"author_name,omitempty"`
	AuthorEmail  string   `json:"author_email,omitempty"`
}

// FindingRef identifies a finding location to attribute via git blame.
type FindingRef struct {
	ID   string `json:"id,omitempty"`
	File string `json:"file"`
	Line int    `json:"line"`
}

// FindingOrigin records the commit and date that introduced a finding line.
type FindingOrigin struct {
	FindingID      string `json:"finding_id,omitempty"`
	File           string `json:"file"`
	Line           int    `json:"line"`
	CommitSHA      string `json:"commit_sha"`
	ShortSHA       string `json:"short_sha"`
	Date           string `json:"date"`
	Summary        string `json:"summary,omitempty"`
	AuthorName     string `json:"author_name,omitempty"`
	AuthorEmail    string `json:"author_email,omitempty"`
	VerifiedMethod string `json:"verified_method"` // "git_blame"
	Error          string `json:"error,omitempty"`
}

// RuleSnapshot is one chronological observation of a written rule's status.
type RuleSnapshot struct {
	RuleID         string `json:"rule_id"`
	RuleTitle      string `json:"rule_title,omitempty"`
	CommitSHA      string `json:"commit_sha"`
	RecordedAt     string `json:"recorded_at"`
	Status         string `json:"status"` // SUPPORTED, CONTRADICTED, UNVERIFIED, BLOCK, ALLOW
	ViolationCount int    `json:"violation_count"`
}

// RuleTrend summarizes when a written rule was first broken and its trend since.
type RuleTrend struct {
	RuleID            string `json:"rule_id"`
	RuleTitle         string `json:"rule_title,omitempty"`
	FirstBrokenCommit string `json:"first_broken_commit,omitempty"`
	FirstBrokenDate   string `json:"first_broken_date,omitempty"`
	LatestCommit      string `json:"latest_commit,omitempty"`
	LatestDate        string `json:"latest_date,omitempty"`
	CurrentStatus     string `json:"current_status"`
	CurrentCount      int    `json:"current_count"`
	PeakCount         int    `json:"peak_count"`
	Observations      int    `json:"observations"`
	Trend             string `json:"trend"` // "clean", "worsening", "improving", "stable", "resolved"
}

// HistoricalDecision represents an architectural or policy decision extracted
// from a commit message or historical document, linked to its exact source.
type HistoricalDecision struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Summary    string `json:"summary"`
	SourceKind string `json:"source_kind"` // "commit" or "doc"
	SourceRef  string `json:"source_ref"`  // commit SHA or repo-relative path:line
	Date       string `json:"date,omitempty"`
}

// WindowReport is the complete output of a bounded incremental history scan.
type WindowReport struct {
	RepoDir            string               `json:"repo_dir"`
	HeadCommit         string               `json:"head_commit"`
	SinceCommit        string               `json:"since_commit,omitempty"`
	Incremental        bool                 `json:"incremental"`
	MaxCommits         int                  `json:"max_commits"`
	IncludeAuthors     bool                 `json:"include_authors"`
	TotalCommits       int                  `json:"total_commits"`
	Offset             int                  `json:"offset"`
	HasMore            bool                 `json:"has_more"`
	IsShallow          bool                 `json:"is_shallow"`
	CommitCount        int                  `json:"commit_count"`
	Commits            []CommitRecord       `json:"commits"`
	ExtractedDecisions []HistoricalDecision `json:"extracted_decisions"`
	ScannedAt          string               `json:"scanned_at"`
}

const (
	recSep   = "\x1e"
	fieldSep = "\x1f"
)

// ScanWindow reads a bounded (and optionally incremental) git history window
// from opts.RepoDir and extracts decisions recorded in commit messages and docs.
func ScanWindow(ctx context.Context, opts Options) (*WindowReport, error) {
	repoDir := strings.TrimSpace(opts.RepoDir)
	if repoDir == "" {
		repoDir = "."
	}
	absRepo, err := filepath.Abs(repoDir)
	if err != nil {
		return nil, fmt.Errorf("resolve repo dir: %w", err)
	}

	maxCommits := opts.MaxCommits
	if !opts.FullHistory {
		if maxCommits <= 0 {
			maxCommits = DefaultMaxCommits
		}
		if maxCommits > HardMaxCommits {
			maxCommits = HardMaxCommits
		}
	}
	skip := opts.Skip
	if skip < 0 {
		skip = 0
	}

	headSHA, err := runGit(ctx, absRepo, "rev-parse", "HEAD")
	if err != nil {
		return nil, fmt.Errorf("read git HEAD in %s: %w", absRepo, err)
	}
	headSHA = strings.TrimSpace(headSHA)

	isShallow := false
	if _, shErr := os.Stat(filepath.Join(absRepo, ".git", "shallow")); shErr == nil {
		isShallow = true
	}

	since, sinceValid := sanitizeHexSHA(opts.SinceCommit)
	incremental := false
	revRange := "HEAD"
	if sinceValid && since != headSHA {
		// Verify SinceCommit is a valid commit in this repo before using range syntax.
		if _, vErr := runGit(ctx, absRepo, "rev-parse", "--verify", since+"^{commit}"); vErr == nil {
			revRange = since + "..HEAD"
			incremental = true
		}
	}

	totalCommits := 0
	if cntRaw, cErr := runGit(ctx, absRepo, "rev-list", "--count", revRange); cErr == nil {
		if parsedCnt, pErr := strconv.Atoi(strings.TrimSpace(cntRaw)); pErr == nil && parsedCnt >= 0 {
			totalCommits = parsedCnt
		}
	}

	args := []string{"log"}
	if !opts.FullHistory && maxCommits > 0 {
		args = append(args, "-n"+strconv.Itoa(maxCommits))
	}
	if skip > 0 {
		args = append(args, "--skip="+strconv.Itoa(skip))
	}
	args = append(args,
		"--date=iso-strict",
		"--name-only",
		fmt.Sprintf("--format=%s%%H%s%%cI%s%%an%s%%ae%s%%s%s%%b%s", recSep, fieldSep, fieldSep, fieldSep, fieldSep, fieldSep, fieldSep),
	)
	if incremental {
		args = append(args, revRange)
	}

	raw, err := runGit(ctx, absRepo, args...)
	if err != nil {
		return nil, fmt.Errorf("git log failed: %w", err)
	}

	commits := ParseGitLog(raw, opts.IncludeAuthors)
	if totalCommits < skip+len(commits) {
		totalCommits = skip + len(commits)
	}
	hasMore := !opts.FullHistory && (skip+len(commits) < totalCommits)
	decisions := ExtractDecisionsFromCommits(commits)
	docDecisions := ExtractDecisionsFromDocs(absRepo)
	decisions = append(decisions, docDecisions...)

	return &WindowReport{
		RepoDir:            absRepo,
		HeadCommit:         headSHA,
		SinceCommit:        since,
		Incremental:        incremental,
		MaxCommits:         maxCommits,
		IncludeAuthors:     opts.IncludeAuthors,
		TotalCommits:       totalCommits,
		Offset:             skip,
		HasMore:            hasMore,
		IsShallow:          isShallow,
		CommitCount:        len(commits),
		Commits:            commits,
		ExtractedDecisions: decisions,
		ScannedAt:          time.Now().UTC().Format(time.RFC3339),
	}, nil
}

// ParseGitLog parses the formatted output of ScanWindow's git log invocation.
func ParseGitLog(raw string, includeAuthors bool) []CommitRecord {
	parts := strings.Split(raw, recSep)
	out := make([]CommitRecord, 0, len(parts))
	for _, p := range parts {
		if strings.TrimSpace(p) == "" {
			continue
		}
		fields := strings.Split(p, fieldSep)
		if len(fields) < 7 {
			continue
		}
		sha := strings.TrimSpace(fields[0])
		if sha == "" {
			continue
		}
		shortSHA := sha
		if len(shortSHA) > 12 {
			shortSHA = shortSHA[:12]
		}
		dateStr := strings.TrimSpace(fields[1])
		authorName := strings.TrimSpace(fields[2])
		authorEmail := strings.TrimSpace(fields[3])
		subject := strings.TrimSpace(fields[4])
		body := strings.TrimSpace(fields[5])

		var files []string
		for _, line := range strings.Split(fields[6], "\n") {
			f := strings.TrimSpace(line)
			if f != "" {
				files = append(files, filepath.ToSlash(f))
			}
		}

		rec := CommitRecord{
			SHA:          sha,
			ShortSHA:     shortSHA,
			Date:         dateStr,
			Subject:      subject,
			Body:         body,
			FilesTouched: files,
		}
		if includeAuthors {
			rec.AuthorName = authorName
			rec.AuthorEmail = authorEmail
		}
		out = append(out, rec)
	}
	return out
}

// AttributeFinding runs `git blame --porcelain` on a single file and 1-based line
// to identify the exact commit and date that introduced the line.
func AttributeFinding(ctx context.Context, repoDir, filePath string, line int, includeAuthors bool) (*FindingOrigin, error) {
	if strings.TrimSpace(filePath) == "" {
		return nil, fmt.Errorf("file path is required")
	}
	if line <= 0 {
		line = 1
	}
	absRepo, err := filepath.Abs(repoDir)
	if err != nil {
		return nil, fmt.Errorf("resolve repo dir: %w", err)
	}

	rel := filepath.ToSlash(strings.TrimSpace(filePath))
	if filepath.IsAbs(filePath) {
		if r, rErr := filepath.Rel(absRepo, filePath); rErr == nil {
			rel = filepath.ToSlash(r)
		}
	}
	rel = strings.TrimPrefix(rel, "./")

	if line < 1 || line > 10000000 {
		return nil, fmt.Errorf("line number %d out of range", line)
	}
	if rel == "" || strings.HasPrefix(rel, "-") || strings.Contains(rel, "..") || strings.ContainsAny(rel, "\x00\r\n") {
		return nil, fmt.Errorf("invalid relative file path")
	}
	lineStr := strconv.Itoa(line)
	lineSpec := lineStr + "," + lineStr
	cmd := exec.CommandContext(ctx, "git", "blame", "--porcelain", "-L", lineSpec, "--", rel)
	cmd.Dir = absRepo
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	raw := stdout.String()
	if err != nil && stderr.Len() > 0 {
		err = fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	if err != nil {
		return nil, fmt.Errorf("git blame %s:%d failed: %w", rel, line, err)
	}
	origin, err := ParseBlamePorcelain(raw, includeAuthors)
	if err != nil {
		return nil, err
	}
	origin.File = rel
	origin.Line = line
	return origin, nil
}

// AttributeFindings attributes a slice of findings against git blame, recording
// per-finding errors cleanly without aborting the batch.
func AttributeFindings(ctx context.Context, repoDir string, findings []FindingRef, includeAuthors bool) []FindingOrigin {
	out := make([]FindingOrigin, 0, len(findings))
	for _, f := range findings {
		orig, err := AttributeFinding(ctx, repoDir, f.File, f.Line, includeAuthors)
		if err != nil {
			out = append(out, FindingOrigin{
				FindingID:      f.ID,
				File:           f.File,
				Line:           f.Line,
				VerifiedMethod: "git_blame",
				Error:          err.Error(),
			})
			continue
		}
		orig.FindingID = f.ID
		out = append(out, *orig)
	}
	return out
}

// ParseBlamePorcelain parses `git blame --porcelain` output for a single line.
// Author metadata is stripped unless includeAuthors is true.
func ParseBlamePorcelain(raw string, includeAuthors bool) (*FindingOrigin, error) {
	lines := strings.Split(raw, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) == "" {
		return nil, fmt.Errorf("empty git blame output")
	}
	headerFields := strings.Fields(lines[0])
	if len(headerFields) < 1 || len(headerFields[0]) < 7 {
		return nil, fmt.Errorf("unexpected git blame header: %q", lines[0])
	}
	sha := headerFields[0]
	shortSHA := sha
	if len(shortSHA) > 12 {
		shortSHA = shortSHA[:12]
	}

	var authorName, authorEmail, summary string
	var ts int64
	for _, ln := range lines[1:] {
		switch {
		case strings.HasPrefix(ln, "author "):
			authorName = strings.TrimSpace(strings.TrimPrefix(ln, "author "))
		case strings.HasPrefix(ln, "author-mail "):
			authorEmail = strings.Trim(strings.TrimSpace(strings.TrimPrefix(ln, "author-mail ")), "<>")
		case strings.HasPrefix(ln, "committer-time "):
			if v, err := strconv.ParseInt(strings.TrimSpace(strings.TrimPrefix(ln, "committer-time ")), 10, 64); err == nil {
				ts = v
			}
		case strings.HasPrefix(ln, "author-time "):
			if ts == 0 {
				if v, err := strconv.ParseInt(strings.TrimSpace(strings.TrimPrefix(ln, "author-time ")), 10, 64); err == nil {
					ts = v
				}
			}
		case strings.HasPrefix(ln, "summary "):
			summary = strings.TrimSpace(strings.TrimPrefix(ln, "summary "))
		}
	}

	dateStr := ""
	if ts > 0 {
		dateStr = time.Unix(ts, 0).UTC().Format(time.RFC3339)
	}

	origin := &FindingOrigin{
		CommitSHA:      sha,
		ShortSHA:       shortSHA,
		Date:           dateStr,
		Summary:        summary,
		VerifiedMethod: "git_blame",
	}
	if includeAuthors {
		origin.AuthorName = authorName
		origin.AuthorEmail = authorEmail
	}
	return origin, nil
}

// ComputeRuleTrends calculates when each written rule was first broken and
// whether violations have been worsening, improving, stable, or resolved since.
func ComputeRuleTrends(snapshots []RuleSnapshot) []RuleTrend {
	byRule := make(map[string][]RuleSnapshot)
	for _, s := range snapshots {
		if strings.TrimSpace(s.RuleID) == "" {
			continue
		}
		byRule[s.RuleID] = append(byRule[s.RuleID], s)
	}

	ruleIDs := make([]string, 0, len(byRule))
	for id := range byRule {
		ruleIDs = append(ruleIDs, id)
	}
	sort.Strings(ruleIDs)

	trends := make([]RuleTrend, 0, len(ruleIDs))
	for _, id := range ruleIDs {
		snaps := byRule[id]
		sort.Slice(snaps, func(i, j int) bool {
			return snaps[i].RecordedAt < snaps[j].RecordedAt
		})

		tr := RuleTrend{
			RuleID:       id,
			Observations: len(snaps),
			Trend:        "clean",
		}
		firstBrokenCount := 0
		for _, s := range snaps {
			if s.RuleTitle != "" {
				tr.RuleTitle = s.RuleTitle
			}
			isBroken := isBrokenSnapshot(s)
			if isBroken && tr.FirstBrokenCommit == "" {
				tr.FirstBrokenCommit = s.CommitSHA
				tr.FirstBrokenDate = s.RecordedAt
				firstBrokenCount = s.ViolationCount
				if firstBrokenCount == 0 {
					firstBrokenCount = 1
				}
			}
			if s.ViolationCount > tr.PeakCount {
				tr.PeakCount = s.ViolationCount
			}
		}

		latest := snaps[len(snaps)-1]
		tr.LatestCommit = latest.CommitSHA
		tr.LatestDate = latest.RecordedAt
		tr.CurrentStatus = latest.Status
		tr.CurrentCount = latest.ViolationCount

		if tr.FirstBrokenCommit != "" {
			if !isBrokenSnapshot(latest) {
				tr.Trend = "resolved"
			} else if latest.ViolationCount > firstBrokenCount {
				tr.Trend = "worsening"
			} else if latest.ViolationCount < firstBrokenCount {
				tr.Trend = "improving"
			} else {
				tr.Trend = "stable"
			}
		}
		trends = append(trends, tr)
	}
	return trends
}

func isBrokenSnapshot(s RuleSnapshot) bool {
	if s.ViolationCount > 0 {
		return true
	}
	switch strings.ToUpper(strings.TrimSpace(s.Status)) {
	case "CONTRADICTED", "BLOCK", "VIOLATED", "FAILED":
		return true
	}
	return false
}

var (
	reCommitADR      = regexp.MustCompile(`(?i)\b(ADR[-_ ]?\d{1,5})\b`)
	reCommitDecision = regexp.MustCompile(`(?im)^(Decision|Rationale|Breaking Change|Supersedes|Architecture)\s*:\s*(.+)$`)
	reDocHeading     = regexp.MustCompile(`(?m)^#\s+(.+)$`)
	reDocDecisionSec = regexp.MustCompile(`(?is)##\s+Decision\s*\n+([^\n#]+)`)
)

// ExtractDecisionsFromCommits scans commit subjects and bodies for recorded
// decisions (ADR references, Decision:/Rationale:/Supersedes: trailers).
func ExtractDecisionsFromCommits(commits []CommitRecord) []HistoricalDecision {
	var out []HistoricalDecision
	seen := make(map[string]bool)
	for _, c := range commits {
		combined := c.Subject + "\n" + c.Body
		adrMatch := reCommitADR.FindString(combined)
		decMatch := reCommitDecision.FindStringSubmatch(combined)
		if adrMatch == "" && len(decMatch) == 0 {
			continue
		}
		key := "commit:" + c.SHA
		if seen[key] {
			continue
		}
		seen[key] = true

		summary := c.Subject
		if len(decMatch) >= 3 {
			summary = strings.TrimSpace(decMatch[1]) + ": " + strings.TrimSpace(decMatch[2])
		}
		id := c.ShortSHA
		if adrMatch != "" {
			id = strings.ToUpper(strings.ReplaceAll(adrMatch, " ", "-"))
		}
		out = append(out, HistoricalDecision{
			ID:         id,
			Title:      c.Subject,
			Summary:    summary,
			SourceKind: "commit",
			SourceRef:  c.SHA,
			Date:       c.Date,
		})
	}
	return out
}

// ExtractDecisionsFromDocs scans docs/adr and docs/decisions for recorded
// decision files and links each to its repository-relative path.
func ExtractDecisionsFromDocs(repoDir string) []HistoricalDecision {
	var out []HistoricalDecision
	dirs := []string{
		filepath.Join(repoDir, "docs", "adr"),
		filepath.Join(repoDir, "docs", "decisions"),
	}
	for _, d := range dirs {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
				continue
			}
			full := filepath.Join(d, e.Name())
			b, err := os.ReadFile(full)
			if err != nil {
				continue
			}
			text := string(b)
			title := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
			if m := reDocHeading.FindStringSubmatch(text); len(m) >= 2 {
				title = strings.TrimSpace(m[1])
			}
			summary := title
			if m := reDocDecisionSec.FindStringSubmatch(text); len(m) >= 2 {
				summary = strings.TrimSpace(m[1])
				if len(summary) > 200 {
					summary = summary[:200] + "..."
				}
			}
			rel, _ := filepath.Rel(repoDir, full)
			rel = filepath.ToSlash(rel)
			out = append(out, HistoricalDecision{
				ID:         strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())),
				Title:      title,
				Summary:    summary,
				SourceKind: "doc",
				SourceRef:  rel + ":1",
			})
		}
	}
	return out
}

func runGit(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("%s", msg)
	}
	return stdout.String(), nil
}

// sanitizeHexSHA validates that raw is a 4..40 character hexadecimal git commit SHA
// and reconstructs it from a constant hex alphabet to prevent git option injection.
func sanitizeHexSHA(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if len(s) < 4 || len(s) > 40 {
		return "", false
	}
	const hexDigits = "0123456789abcdef"
	buf := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			buf[i] = hexDigits[c-'0']
		case c >= 'a' && c <= 'f':
			buf[i] = hexDigits[10+(c-'a')]
		case c >= 'A' && c <= 'F':
			buf[i] = hexDigits[10+(c-'A')]
		default:
			return "", false
		}
	}
	return string(buf), true
}
