# Agent handoff

Hand work between coding agents (Claude Code, Codex or any shell-capable agent) through Garuda's existing continuity tools: `garuda.create_task`, `garuda.handoff` and `garuda.resume`. [`scripts/agent_handoff.py`](../scripts/agent_handoff.py) drives them over stdio, so an agent needs only a shell. Native MCP support isn't required.

## Publish

Write the parts only you know into a JSON file: what you did, what is left and why.

```json
{
  "current_task": "Python parser: stop losing code after triple-quoted strings",
  "assigned_scope": ["internal/ast/python/"],
  "completed_work": ["three parser fixes with regression tests (PR #254)"],
  "pending_work": ["more quote edge-case fixtures"],
  "acceptance_criteria": ["go test ./internal/ast/python/ passes"],
  "tests_executed": [{"cmd": "go test ./internal/ast/python/", "result": "ok"}],
  "failed_experiments": ["first regression test did not fail on main; replaced with the exact failing lines"],
  "known_defects": [], "blockers": [], "decisions": [], "evidence": [], "dependencies": [],
  "next_actions": ["add fixtures for nested f-strings"],
  "code_claims": [{"symbol": "skipTripleQuoted", "file": "internal/ast/python/parser.go"}]
}
```

```bash
scripts/agent_handoff.py publish --task <shared-task-name> --from claude --to codex --narrative notes.json
```

`publish` records the repository facts itself: remote, branch, worktree, commit, whether the tree is dirty, changed files against `origin/main`, Garuda's graph fingerprint and a digest of `policies/`. It stores everything as one `garuda.continuity/v1` envelope with both structured fields and a Markdown summary. Commit and push before publishing: another checkout can't see uncommitted work.

## Resume

```bash
scripts/agent_handoff.py latest --task <shared-task-name> --agent codex          # Markdown summary
scripts/agent_handoff.py latest --task <shared-task-name> --agent codex --json   # full envelope
scripts/agent_handoff.py verify --task <shared-task-name> --agent codex          # exit 0 only if every check passes
```

The shared task name is the discovery key: `garuda.resume` resolves it to the task's newest active checkpoint, and `inspect_only` leaves the checkpoint unconsumed. `verify` checks that:

- the commit exists, the sender's work was committed, and the pushed branch points at it;
- the graph fingerprint reproduces when the receiver has the same tree;
- the policy digest is unchanged;
- each `code_claims` entry names a symbol that Garuda's graph finds in the stated file.

When you're done, publish your own handoff under the same task name.

## Configuration

| Variable | Default | Purpose |
|---|---|---|
| `GARUDA_BIN` | `garuda` on `PATH` | analyzer used for the graph fingerprint and claim checks |
| `GARUDA_MCP_BIN` | `garuda-mcp` next to `GARUDA_BIN` | MCP server holding the handoff records |
| `GARUDA_HANDOFF_MCP_CWD` | `--repo` | directory whose `.env` configures `garuda-mcp` (database, tenant, workspace) |
| `GARUDA_HANDOFF_WORKSPACE` | `go-validation-10` | workspace name recorded in the envelope |

Fingerprints are only comparable across checkouts with Engine builds that include #240.
