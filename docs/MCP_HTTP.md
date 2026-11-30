# Connect to Garuda by URL

`garuda-mcp --http` serves Garuda's MCP tools over HTTP, so AI clients can add Garuda by URL instead of launching a local command.

## First, which kind of client do you have?

Where the client runs decides what URL works.

| Client | Where it connects from | What it needs | Works today |
| :--- | :--- | :--- | :--- |
| Claude Code, Cursor, Windsurf, VS Code, Codex CLI, Gemini CLI | Your computer | `http://127.0.0.1:8096/mcp` | **Yes** |
| Claude Desktop | Your computer | A local command (stdio) | **Yes**, with the stdio config below |
| Devin | Devin's cloud | A public HTTPS URL and a token | **Yes**, through a tunnel (below) |
| claude.ai, ChatGPT, the Gemini app | The provider's cloud | A public HTTPS URL and OAuth sign-in | **Not yet**: Garuda does not offer OAuth sign-in yet |

Web apps such as the Gemini app, claude.ai and ChatGPT connect from their own servers, not from your browser. They cannot reach `127.0.0.1` on your laptop (that address means "this machine" to them), so a local URL always fails there with "could not be reached". `https://127.0.0.1:8096` fails everywhere unless you have set up a certificate (below), because the server speaks plain HTTP by default.

The **Client ID** and **Client secret** fields in those web apps are for servers that sign users in with OAuth: the server's operator registers the app and issues them. Garuda does not have an OAuth sign-in yet, so there is nothing to put there. Use one of the clients marked "Yes" above, or Garuda Teams when its hosted connection is available.

## 1. Start the server

```bash
garuda-mcp --http
# garuda-mcp: serving MCP over HTTP at http://127.0.0.1:8096/mcp
```

Keep that terminal open. It uses the same database and workspace as the rest of Garuda (`DATABASE_URL`, `GARUDA_WORKSPACE`, `.env`), so run setup first.

| Setting | Meaning |
| :--- | :--- |
| `--http [addr]` or `GARUDA_MCP_HTTP_ADDR` | Address to listen on (default `127.0.0.1:8096`) |
| `GARUDA_MCP_HTTP_TOKEN` | Bearer token clients must send as `Authorization: Bearer <token>`. Required to listen on any address other than localhost, or to be reached through a tunnel or proxy |
| `GARUDA_MCP_HTTP_TLS_CERT`, `GARUDA_MCP_HTTP_TLS_KEY` | Certificate and key files to serve HTTPS directly |
| `GARUDA_MCP_HTTP_TENANT_ID`, `GARUDA_MCP_HTTP_WORKSPACES` | Pin the server to one tenant and a comma-separated list of workspaces; tool calls naming any other are refused |
| `GARUDA_MCP_HTTP_ALLOWED_ORIGINS` | Origins allowed past the origin check besides localhost. Browser-based clients are not supported yet (no CORS preflight) |
| `GARUDA_MCP_ALLOWED_ROOTS` | Extra directories tools may read, beyond the workspace, the repository Garuda runs from and `~/.garuda/repos` (separated by `:`, or `;` on Windows) |
| `GARUDA_MCP_READ_ONLY=true` | Reject tools that change state |

Without a token, Garuda only answers requests addressed to `localhost` or `127.0.0.1`, even if a tunnel forwards other traffic to it.

**Who a token trusts.** The token is one credential for the whole server: anyone holding it can use every tool on every workspace the server's database holds. That suits one person or one team on a self-hosted install. To limit a server to one tenant and its workspaces, set `GARUDA_MCP_HTTP_TENANT_ID` and `GARUDA_MCP_HTTP_WORKSPACES`; do not share one server and token between separate customers or trust domains.

## 2. Add it to your client

Locally, no token is needed. If you set `GARUDA_MCP_HTTP_TOKEN`, add the `Authorization` header shown in each example.

**Claude Code**

```bash
claude mcp add --transport http garuda http://127.0.0.1:8096/mcp
# with a token:
claude mcp add --transport http garuda http://127.0.0.1:8096/mcp --header "Authorization: Bearer $GARUDA_MCP_HTTP_TOKEN"
```

**Cursor** (`~/.cursor/mcp.json`, or `.cursor/mcp.json` in a project)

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

**Windsurf** (`~/.codeium/windsurf/mcp_config.json`; note the key is `serverUrl`)

```json
{
  "mcpServers": {
    "garuda": {
      "serverUrl": "http://127.0.0.1:8096/mcp",
      "headers": { "Authorization": "Bearer <token>" }
    }
  }
}
```

**VS Code (GitHub Copilot)** (`.vscode/mcp.json`)

```json
{
  "servers": {
    "garuda": {
      "type": "http",
      "url": "http://127.0.0.1:8096/mcp",
      "headers": { "Authorization": "Bearer <token>" }
    }
  }
}
```

**Codex CLI** (`~/.codex/config.toml`)

```toml
[mcp_servers.garuda]
url = "http://127.0.0.1:8096/mcp"
bearer_token_env_var = "GARUDA_MCP_HTTP_TOKEN"   # only if you set a token
```

or `codex mcp add garuda --url http://127.0.0.1:8096/mcp`.

**Gemini CLI** (`~/.gemini/settings.json`; note the key is `httpUrl`)

```json
{
  "mcpServers": {
    "garuda": {
      "httpUrl": "http://127.0.0.1:8096/mcp",
      "headers": { "Authorization": "Bearer <token>" }
    }
  }
}
```

**Claude Desktop** connects most reliably through a local command rather than a URL. In `claude_desktop_config.json` (Settings → Developer → Edit config):

```json
{
  "mcpServers": {
    "garuda": {
      "command": "garuda-mcp",
      "env": {
        "DATABASE_URL": "postgres://test:test@127.0.0.1:5433/garuda_test?sslmode=disable",
        "GARUDA_WORKSPACE": "default"
      }
    }
  }
}
```

`garuda init` writes this for you. Use your own `DATABASE_URL` if you changed it, and the full path to `garuda-mcp` if it is not on your `PATH`.

## 3. Reach it from a cloud service (Devin)

Cloud services need a public HTTPS address. A tunnel gives your local server one without opening ports. Always set a token first: anyone who has the tunnel URL and the token can use your Garuda tools.

```bash
export GARUDA_MCP_HTTP_TOKEN="$(openssl rand -hex 24)"
garuda-mcp --http                                   # still listens on 127.0.0.1
cloudflared tunnel --url http://127.0.0.1:8096      # in a second terminal
# prints https://<random-name>.trycloudflare.com
```

The URL to add is `https://<random-name>.trycloudflare.com/mcp`.

**Devin**: Customize → MCPs → New MCP. Transport **HTTP**, the URL above, authentication **Authorization header** with the value `Bearer <your token>`. Click **Test tools**.

A quick tunnel's address changes each time you restart it; a named Cloudflare tunnel or your own domain keeps it fixed. To serve HTTPS yourself on a server instead, listen on a reachable address with a token and a certificate:

```bash
GARUDA_MCP_HTTP_TOKEN=<token> \
GARUDA_MCP_HTTP_TLS_CERT=/etc/ssl/garuda.crt GARUDA_MCP_HTTP_TLS_KEY=/etc/ssl/garuda.key \
garuda-mcp --http 0.0.0.0:8096
```

or put Garuda behind a reverse proxy such as Caddy or nginx that handles HTTPS.

## Troubleshooting

| Symptom | Cause and fix |
| :--- | :--- |
| "The MCP server could not be reached" in a web app | Web apps connect from the cloud and cannot reach `127.0.0.1`; see the table at the top |
| Connection refused | `garuda-mcp --http` is not running, or is listening on another port |
| 401 Unauthorized | A token is set and the client did not send `Authorization: Bearer <token>`, or sent a different one |
| 403 "only answers requests addressed to localhost" | The request came through a tunnel or proxy and no token is set; set `GARUDA_MCP_HTTP_TOKEN` |
| 404 session not found | The session idled out (30 minutes) or the server restarted; the client reconnects on its own, or reconnect it |
| `path_not_allowed` from a tool | The path is outside the workspace and allowed folders; add its parent to `GARUDA_MCP_ALLOWED_ROOTS` |

## How it behaves

- Streamable HTTP transport, MCP protocol version 2025-06-18. Each `initialize` starts a session; the server returns its id in the `Mcp-Session-Id` header and the client sends it on every later request.
- Each session has its own state, and its requests run one at a time.
- Sessions idle for 30 minutes are closed; `DELETE /mcp` with the session header ends one.
- Responses are JSON. The server opens no event stream, so `GET /mcp` returns 405.
- `GET /healthz` reports whether the server is up.
- Tool arguments that name files or folders must resolve inside the workspace or the allowed folders.
