// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package talon

import "strings"

// cliContractTemplate is written to .garuda/CLI_CONTRACT.md by `garuda talon
// init`: the commands an AI agent can run from a terminal, each with JSON
// output, and what to do with the result. Keep every command here real;
// cli_contract_test.go checks them against the registered flags.
const cliContractTemplate = `# Garuda CLI contract for AI agents

Use these commands from a terminal when the Garuda MCP tools are not available. The brief and the checks print JSON with ` + "`--json`" + `; parse that, not the human-readable output. Workspace: ` + "`{{WORKSPACE}}`" + `.

## Before you edit

` + "```bash" + `
garuda talon brief --target <symbol-or-file> --workspace {{WORKSPACE}} --json
` + "```" + `

Returns the callers, blast radius and the team's rules that govern the target. Read it before changing a heavily used symbol.

## After you edit

` + "```bash" + `
garuda talon guard . --workspace {{WORKSPACE}} --json            # uncommitted changes
garuda talon guard . --workspace {{WORKSPACE}} --staged --json   # staged changes
garuda talon guard . --workspace {{WORKSPACE}} --diff main...HEAD --json
` + "```" + `

Read ` + "`outcome`" + ` and ` + "`agent_should_proceed`" + `:

| outcome | What to do |
| :--- | :--- |
| ALLOW | Continue. |
| WARN | Continue, and mention the warnings to the person. |
| REVIEW | Stop and ask a person. ` + "`coverage_gate.reason`" + ` says when part of the change could not be analysed. |
| BLOCK | Fix what ` + "`self_repair_instructions`" + ` lists, then run the guard again. Never bypass it. |

` + "`evidence_coverage.verdict`" + ` is COMPLETE, PARTIAL or INCONCLUSIVE; ` + "`evidence_coverage.gaps`" + ` lists what was not analysed.

## Checking a whole change set (CI or before a pull request)

` + "```bash" + `
garuda check . --workspace {{WORKSPACE}} --diff main...HEAD --json
` + "```" + `

Same decision, as ` + "`governance_outcome`" + `, plus ` + "`impacted_entities`" + ` (what the change can affect, most severe first).

## Keeping the map current

` + "```bash" + `
garuda analyze . --workspace {{WORKSPACE}} --incremental --save   # after editing files
garuda docs ingest <file-or-folder>                               # new ADRs or design docs (.md, .pdf, .docx, .txt, .rst)
garuda brief --json                                               # workspace overview
` + "```" + `

## Rules

- Run the guard after every edit, not only at the end.
- Do not edit ` + "`.garuda/`" + `, policies or hooks to make a check pass.
- If a command fails or prints no JSON, treat the result as BLOCK and tell the person.
`

// RenderCLIContract returns the CLI contract for a workspace.
func RenderCLIContract(workspace string) string {
	if strings.TrimSpace(workspace) == "" {
		workspace = "default"
	}
	return strings.ReplaceAll(cliContractTemplate, "{{WORKSPACE}}", workspace)
}
