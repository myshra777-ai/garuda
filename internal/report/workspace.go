// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package report

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// WorkspaceInputs are the dashboard API responses a workspace report is
// built from, as raw JSON. Any of them may be empty.
type WorkspaceInputs struct {
	Stats     []byte // /api/v1/dashboard/stats
	TalonHub  []byte // /api/v1/dashboard/talon-hub
	DocsGraph []byte // /api/v1/dashboard/docs-graph
	Check     []byte // /api/v1/dashboard/checks/latest
	Version   string
	Generated time.Time
}

type statsJSON struct {
	Workspace     string `json:"workspace"`
	Repositories  int    `json:"repositories"`
	Packages      int    `json:"packages"`
	Entities      int    `json:"entities"`
	Relationships int    `json:"relationships"`
	Files         int    `json:"files"`
	RepoStats     []struct {
		Name          string `json:"name"`
		CurrentCommit string `json:"current_commit"`
		LastAnalyzed  string `json:"last_analyzed"`
		Languages     []struct {
			Name       string  `json:"name"`
			Percentage float64 `json:"percentage"`
		} `json:"languages"`
	} `json:"repo_stats"`
	Build struct {
		Commit string `json:"commit"`
	} `json:"build"`
}

type talonJSON struct {
	RiskHubs []struct {
		Name             string `json:"name"`
		Kind             string `json:"kind"`
		Package          string `json:"package"`
		File             string `json:"file"`
		InboundCallers   int    `json:"inbound_callers"`
		TransitiveRadius int    `json:"transitive_radius"`
		RiskScore        int    `json:"risk_score"`
		RiskTier         string `json:"risk_tier"`
	} `json:"risk_hubs"`
	CriticalHubs int `json:"critical_hubs_count"`
	HighHubs     int `json:"high_hubs_count"`
}

type docsJSON struct {
	Stats struct {
		TotalDocuments     int `json:"total_documents"`
		TotalComponents    int `json:"total_components"`
		VerifiedComponents int `json:"verified_components"`
		ContradictedCount  int `json:"contradicted_count"`
	} `json:"stats"`
	Components []struct {
		DocTitle  string `json:"doc_title"`
		DocPath   string `json:"doc_path"`
		Line      int    `json:"line"`
		Modality  string `json:"modality"`
		Subject   string `json:"subject"`
		Predicate string `json:"predicate"`
		Object    string `json:"object"`
		Statement string `json:"statement"`
		Status    string `json:"status"`
		Reason    string `json:"reason"`
	} `json:"components"`
	Coverage struct {
		Eligible int `json:"eligible"`
		Ingested int `json:"ingested"`
		Omitted  []struct {
			Path   string `json:"path"`
			Reason string `json:"reason"`
		} `json:"omitted"`
	} `json:"document_coverage"`
}

type checkJSON struct {
	Available bool            `json:"available"`
	Decision  json.RawMessage `json:"decision"`
	Outcome   string          `json:"outcome"`
	Coverage  string          `json:"coverage"`
	CreatedAt string          `json:"created_at"`
}

func fmtInt(n int) string {
	s := fmt.Sprintf("%d", n)
	if n < 0 {
		return s
	}
	var out []byte
	for i := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, s[i])
	}
	return string(out)
}

// repoPath shortens a path inside a Garuda clone (~/.garuda/repos/<slug>/)
// to its path in the repository.
func repoPath(p string) string {
	if i := strings.Index(p, "/.garuda/repos/"); i >= 0 {
		rest := p[i+len("/.garuda/repos/"):]
		if j := strings.IndexByte(rest, '/'); j >= 0 {
			return rest[j+1:]
		}
	}
	return p
}

func short(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func titleCase(s string) string {
	s = strings.ToLower(s)
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// statusWords turns a rule status into plain words.
func statusWords(s string) string {
	switch strings.ToUpper(s) {
	case "SUPPORTED":
		return "Holds"
	case "CONTRADICTED":
		return "Broken"
	case "UNVERIFIED", "":
		return "Not decided from code"
	default:
		return titleCase(s)
	}
}

// RenderWorkspace builds the workspace report PDF.
func RenderWorkspace(in WorkspaceInputs) ([]byte, error) {
	var st statsJSON
	var th talonJSON
	var dg docsJSON
	var ck checkJSON
	if len(in.Stats) > 0 {
		if err := json.Unmarshal(in.Stats, &st); err != nil {
			return nil, fmt.Errorf("stats: %w", err)
		}
	}
	if len(in.TalonHub) > 0 {
		_ = json.Unmarshal(in.TalonHub, &th)
	}
	if len(in.DocsGraph) > 0 {
		_ = json.Unmarshal(in.DocsGraph, &dg)
	}
	if len(in.Check) > 0 {
		_ = json.Unmarshal(in.Check, &ck)
	}
	gen := in.Generated
	if gen.IsZero() {
		gen = time.Now().UTC()
	}
	ws := st.Workspace
	if ws == "" {
		ws = "workspace"
	}
	footer := fmt.Sprintf("Garuda %s report: %s, generated %s", in.Version, ws, gen.Format("2 Jan 2006 15:04 MST"))
	d := New("Garuda report: "+ws, footer)

	d.Heading("Garuda report: "+ws, 1)
	var meta []string
	for _, r := range st.RepoStats {
		m := r.Name
		if r.CurrentCommit != "" {
			m += " @ " + short(r.CurrentCommit, 12)
		}
		meta = append(meta, m)
	}
	if len(meta) > 0 {
		d.Note("Repositories: " + strings.Join(meta, "; ") + ". Generated " + gen.Format("2 January 2006, 15:04 MST") + ".")
	} else {
		d.Note("Generated " + gen.Format("2 January 2006, 15:04 MST") + ".")
	}

	// At a glance.
	d.Heading("At a glance", 2)
	langs := map[string]float64{}
	for _, r := range st.RepoStats {
		for _, l := range r.Languages {
			langs[l.Name] += l.Percentage / float64(max(1, len(st.RepoStats)))
		}
	}
	type lp struct {
		n string
		p float64
	}
	var lps []lp
	for n, p := range langs {
		lps = append(lps, lp{n, p})
	}
	sort.Slice(lps, func(i, j int) bool { return lps[i].p > lps[j].p })
	var langParts []string
	for _, l := range lps {
		if l.p >= 1 {
			langParts = append(langParts, fmt.Sprintf("%s %.0f%%", l.n, l.p))
		}
	}
	rows := [][]string{
		{"Repositories", fmtInt(st.Repositories)},
		{"Symbols (functions, types, classes)", fmtInt(st.Entities)},
		{"Links (calls and type uses)", fmtInt(st.Relationships)},
		{"Files", fmtInt(st.Files)},
	}
	if len(langParts) > 0 {
		rows = append(rows, []string{"Languages", strings.Join(langParts, ", ")})
	}
	if len(th.RiskHubs) > 0 {
		rows = append(rows, []string{"Riskiest code (top 15)", fmt.Sprintf("%d critical, %d high", th.CriticalHubs, th.HighHubs)})
	}
	if len(in.DocsGraph) > 0 {
		docs := fmtInt(dg.Stats.TotalDocuments)
		if dg.Coverage.Eligible > dg.Coverage.Ingested && dg.Coverage.Eligible > 0 {
			docs = fmt.Sprintf("%s of %s found", fmtInt(dg.Coverage.Ingested), fmtInt(dg.Coverage.Eligible))
		}
		rows = append(rows,
			[]string{"Team documents read", docs},
			[]string{"Rules extracted from them", fmtInt(dg.Stats.TotalComponents)},
		)
		holds, broken, open := 0, 0, 0
		for _, c := range dg.Components {
			switch strings.ToUpper(c.Status) {
			case "SUPPORTED":
				holds++
			case "CONTRADICTED":
				broken++
			default:
				open++
			}
		}
		rows = append(rows, []string{"Rule results", fmt.Sprintf("%d broken, %d hold, %d not decided from code", broken, holds, open)})
	}
	if ck.Available && ck.Outcome != "" {
		c := ck.Outcome
		if ck.Coverage != "" {
			c += ", coverage " + ck.Coverage
		}
		rows = append(rows, []string{"Latest change check", c})
	}
	d.Table([]string{"", ws}, rows, []float64{0.42, 0.58})

	// Riskiest code.
	if len(th.RiskHubs) > 0 {
		d.Heading("Where a change breaks the most", 2)
		d.Paragraph("Direct dependents are the distinct production functions and types that call or use a symbol; reach counts production symbols within three steps. Tests and generated code are left out of both.")
		var hr [][]string
		for i, h := range th.RiskHubs {
			if i >= 15 {
				break
			}
			loc := repoPath(h.File)
			if loc == "" {
				loc = h.Package
			}
			hr = append(hr, []string{
				fmt.Sprint(i + 1), h.Name, h.Kind,
				fmt.Sprintf("%s (%d)", titleCase(h.RiskTier), h.RiskScore),
				fmtInt(h.InboundCallers), fmtInt(h.TransitiveRadius), loc,
			})
		}
		d.Table([]string{"#", "Symbol", "Kind", "Tier (score)", "Direct", "Reach", "File or package"}, hr,
			[]float64{0.05, 0.24, 0.1, 0.13, 0.09, 0.09, 0.30})
	}

	// Rules.
	if len(dg.Components) > 0 {
		d.Heading("Rules from your documents", 2)
		comps := dg.Components
		order := map[string]int{"CONTRADICTED": 0, "SUPPORTED": 1}
		sort.SliceStable(comps, func(i, j int) bool {
			oi, ok := order[strings.ToUpper(comps[i].Status)]
			if !ok {
				oi = 2
			}
			oj, ok := order[strings.ToUpper(comps[j].Status)]
			if !ok {
				oj = 2
			}
			return oi < oj
		})
		var rr [][]string
		for i, c := range comps {
			if i >= 60 {
				break
			}
			rule := c.Statement
			if rule == "" {
				rule = strings.TrimSpace(fmt.Sprintf("%s %s %s %s", c.Subject, strings.ReplaceAll(c.Modality, "_", " "), strings.ToLower(c.Predicate), c.Object))
			}
			src := repoPath(c.DocPath)
			if src == "" {
				src = c.DocTitle
			}
			if c.Line > 0 {
				src = fmt.Sprintf("%s:%d", src, c.Line)
			}
			result := statusWords(c.Status)
			if c.Reason != "" {
				result += ": " + c.Reason
			}
			rr = append(rr, []string{rule, src, result})
		}
		d.Table([]string{"Rule", "Where it is written", "Result"}, rr, []float64{0.38, 0.27, 0.35})
		if len(comps) > 60 {
			d.Note(fmt.Sprintf("%d more rules are listed in the dashboard.", len(comps)-60))
		}
	}

	if len(dg.Coverage.Omitted) > 0 {
		d.Heading("Documents not read", 2)
		for i, o := range dg.Coverage.Omitted {
			if i >= 20 {
				d.Note(fmt.Sprintf("and %d more.", len(dg.Coverage.Omitted)-20))
				break
			}
			d.Bullet(fmt.Sprintf("%s (%s)", repoPath(o.Path), strings.ReplaceAll(o.Reason, "_", " ")))
		}
	}

	d.Heading("About this report", 2)
	aboutText := "Garuda builds this report from a static analysis of the code and the documents it found in the repository. Calls made through dependency injection, reflection or framework hooks may not appear in a static graph, so dependent counts are a floor. A rule \"not decided from code\" needs a person or runtime evidence to judge."
	if st.Build.Commit != "" {
		aboutText += " Garuda build " + short(st.Build.Commit, 12) + "."
	}
	d.Paragraph(aboutText)
	return d.Bytes(), nil
}
