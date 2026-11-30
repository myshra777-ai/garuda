# Connect to Garuda by URL

Most AI clients can add an MCP server either by launching a local command (stdio) or by URL. `garuda-mcp --http` serves the same tools over HTTP, so you can add Garuda by URL.

## Start the server

```bash
# Local only: listens on 127.0.0.1:8096, no token needed
garuda-mcp --http

# On a server other machines can reach: a token is required
export GARUDA_MCP_HTTP_TOKEN="$(openssl rand -hex 24)"
garuda-mcp --http 0.0.0.0:8096
```

The endpoint is `http://<host>:8096/mcp`. Garuda refuses to listen on a non-local address without a token of at least 24 characters. Put it behind HTTPS (a reverse proxy such as Caddy or nginx) before exposing it beyond your network.

| Setting | Meaning |
| :--- | :--- |
| `--http [addr]` or `GARUDA_MCP_HTTP_ADDR` | Address to listen on (default `127.0.0.1:8096`) |
| `GARUDA_MCP_HTTP_TOKEN` | Bearer token clients must send as `Authorization: Bearer <token>` |
| `GARUDA_MCP_HTTP_ALLOWED_ORIGINS` | Comma-separated browser origins allowed besides localhost |
| `GARUDA_MCP_READ_ONLY=true` | Reject tools that change state, as over stdio |
| `GARUDA_MCP_ALLOWED_ROOTS` | Extra directories tools may read, beyond the workspace, the repository Garuda runs from and `~/.garuda/repos` (separated by `:`, or `;` on Windows) |

The server uses the same database and workspace settings as `garuda-mcp` over stdio (`DATABASE_URL`, `GARUDA_WORKSPACE`, `.env`).

## Add it to your client

**Claude Code**

```bash
claude mcp add --transport http garuda http://127.0.0.1:8096/mcp \
  --header "Authorization: Bearer $GARUDA_MCP_HTTP_TOKEN"
```

**Cursor** (`.cursor/mcp.json`)

```json
{
  "mcpServers": {
    "garuda": {
      "url": "http://127.0.0.1:8096/mcp",
      "headers": { "Authorization": "Bearer <token>" }
    }
  }
}
```

Other clients that support MCP over HTTP (Codex, Gemini CLI and others) take the same two things in their settings: the URL and the `Authorization` header. Check your client's documentation for where they go.

Connectors added in a web app (for example a custom connector on claude.ai) need a public HTTPS address and usually sign-in with OAuth, which this server does not provide yet.

## How it behaves

- Streamable HTTP transport, MCP protocol version 2025-06-18. Each `initialize` starts a session; the server returns its id in the `Mcp-Session-Id` header and the client sends it on every later request.
- Each session has its own state, and its requests run one at a time, as over stdio.
- Sessions idle for 30 minutes are closed; a closed or unknown session gets HTTP 404, which tells the client to start a new one. `DELETE /mcp` with the session header ends a session.
- Responses are JSON. The server opens no event stream, so `GET /mcp` returns 405.
- `GET /healthz` reports whether the server is up.
