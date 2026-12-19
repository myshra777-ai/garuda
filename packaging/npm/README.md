# garuda-guard

Guardrails for AI coding agents. Garuda gives Claude Code, Cursor and Codex the context before they edit, checks the change against your architecture rules, blocks what breaks them, and keeps a tamper-evident record. The first Engine command downloads and verifies a release binary. The built-in offline tour skips that step.

```bash
npx garuda-guard demo                 # guided local dashboard in an interactive terminal
npx garuda-guard demo --offline       # sample only, skip Engine download
npx garuda-guard demo --no-open       # print the file URL without opening a browser
npx garuda-guard demo --terminal      # original CLI walkthrough
npx garuda-guard demo --json          # original Engine report
npx garuda-guard --help
npx -y -p garuda-guard garuda-mcp     # the MCP server, for Claude Code, Cursor, Codex
```

The interactive tour compares two sample payment calls. Repair the edit, verify an unsigned SHA-256 chain and save a demo checkpoint for a simulated reviewer. The local page makes no model calls and requires no database. Only the optional Go scan metrics come from the Engine. The tour never issues a production verdict or Merkle receipt.

Use `--web` to generate a file in CI or when piping output. Otherwise those contexts keep the terminal demo. Open the generated file in a modern browser with Web Crypto, then remove the temporary directory when finished.

- Needs Node 18 or newer and the `tar` command (included with Windows 10+, macOS and Linux).
- The first Engine run downloads one archive from GitHub Releases and checks its SHA-256 against `SHA256SUMS.txt`. It refuses to run if the check fails.
- Most commands that store decisions need PostgreSQL. To set everything up, including a private database, follow [INSTALL.md](https://github.com/myshra777-ai/garuda/blob/main/INSTALL.md).
- On Windows PCs with Smart App Control or a work policy, Windows can refuse the unsigned program. See the troubleshooting table in INSTALL.md.

Source and docs: <https://github.com/myshra777-ai/garuda>. Apache 2.0.
