# Garuda native editor integration

The [VS Code extension source](../vscode-extension/) implements a native editor interface to Garuda Engine. This is an extension, not a standalone IDE. The existing [integration evidence](../EVIDENCE.md#vs-code-integration-evidence) records exercised editor surfaces; it is not a new v2.0.0 native extension acceptance run.

| Surface | Implemented behavior |
|---|---|
| Go hover | Upstream callers, downstream dependencies and graph visualizer link |
| Diagnostics | Recorded runtime contradiction markers refreshed on open/save |
| Ledger | Block height, state, entities, claims and root summaries |
| Contradictions | Browse recorded contradictions and jump to source |
| Status bar | Ledger status, contradiction count and offline indicator |
| Refresh / reanalysis | Refresh diagnostics and views or trigger workspace AST analysis |
| Periodic refresh | Status and tree views update every 15 seconds |

The source connects through local MCP/CLI processes and database configuration. The extension expects an accessible Engine, suitable workspace data and configured executable/database/daemon. The hover registration is Go-only. It is not a continuously reindexing analyzer or a replacement for Talon and CI.

## Installation status

The current tracked extension directory contains TypeScript and compiled JavaScript but lacks a tracked `package.json` manifest. No VSIX is included in the v2.0.0 release assets inspected for this documentation update. Standard extension packaging, fresh installation, current MCP contract compatibility, workspace selection and VS Code/Cursor/Windsurf extension acceptance need verification before publishing installation steps or claiming native compatibility across editors.

For compatible assistants inside editors use the separate [MCP setup](MCP_HTTP.md) today. Use the [Prompt Guide](PROMPT_GUIDE.md), [Talon](TALON.md), [CLI guide](CLI_DECISION_GUIDE.md) and [dashboard](DASHBOARD_WALKTHROUGH.md) for workflows independent of native extension packaging.
