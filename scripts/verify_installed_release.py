#!/usr/bin/env python3
"""Verify a running installer acceptance fixture without logging credentials."""
import http.cookiejar
import json
import os
import subprocess
from pathlib import Path
from urllib import parse, request

BASE = "http://127.0.0.1:8080"
cookies = http.cookiejar.CookieJar()
client = request.build_opener(request.HTTPCookieProcessor(cookies))
with client.open(f"{BASE}/health", timeout=20) as response:
    if response.status != 200:
        raise SystemExit("API health probe failed")
form = parse.urlencode({"email": os.environ["GARUDA_EMAIL"], "password": os.environ["GARUDA_PASSWORD"]})
with client.open(f"{BASE}/login", form.encode(), timeout=20) as response:
    if response.status != 200 or parse.urlparse(response.url).path != "/dashboard" or not cookies:
        raise SystemExit("Dashboard login failed")
with client.open(f"{BASE}/api/v1/workspaces", timeout=20) as response:
    workspaces = json.load(response)
    if not any(item["name"] == os.environ["GARUDA_WORKSPACE"] for item in workspaces):
        raise SystemExit("Initialized workspace missing from authenticated listing")
binary = (Path("bin") / ("garuda-mcp.exe" if os.name == "nt" else "garuda-mcp")).resolve()
initialize = {"jsonrpc":"2.0","id":1,"method":"initialize","params":{
    "protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"release-acceptance","version":"1"}}}
proc = subprocess.run([str(binary)],input=json.dumps(initialize)+"\n",capture_output=True,text=True,timeout=25)
for line in proc.stdout.splitlines():
    try:
        reply = json.loads(line)
    except ValueError:
        continue
    if reply.get("id") == 1 and reply.get("result",{}).get("serverInfo"):
        print("API health, Dashboard login, workspace isolation and MCP handshake passed")
        break
else:
    raise SystemExit("MCP did not complete its handshake")
