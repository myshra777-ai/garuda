#!/usr/bin/env python3
"""Prepare a web plugin ZIP from a reviewed remote MCP config; no deployment."""
import argparse
import json
from pathlib import Path
from urllib.parse import urlsplit
from zipfile import ZIP_DEFLATED, ZipFile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]

def https_url(value):
    u = urlsplit(value)
    if u.scheme != "https" or not u.hostname or u.username or u.password or u.fragment or u.hostname in {"localhost", "127.0.0.1", "::1"}:
        raise ValueError("Expected a public HTTPS URL without credentials or fragment")
    return value

def main():
    p = argparse.ArgumentParser(description=__doc__)
    for key in ("mcp-config", "support-url", "privacy-url", "terms-url", "output"):
        p.add_argument("--" + key, required=True)
    a = p.parse_args()
    config = json.loads(Path(a.mcp_config).read_text(encoding="utf-8"))
    servers = config.get("mcpServers", {})
    if set(servers) != {"garuda"}:
        p.error("Supply exactly one reviewed remote Garuda server")
    server = servers["garuda"]
    https_url(server["url"])
    if server.get("type") != "streamable-http" or any(k in server for k in ("command", "args", "env", "headers")):
        p.error("Only remote Streamable HTTP without embedded local execution or headers")
    auth = server.get("extensions", {}).get("com.openai", {}).get("auth", {})
    if not auth.get("type"):
        p.error("Explicit reviewed OpenAI authentication settings are required")
    # Do not accept inline secrets in configuration, including nested OAuth fields.
    def reject_secrets(obj):
        if isinstance(obj, dict):
            for key, val in obj.items():
                if key.lower().replace("_", "").replace("-", "") in {"clientsecret", "password", "accesstoken", "refreshtoken", "apikey", "authorization", "headers"}:
                    raise ValueError("Do not include credentials in the plugin package")
                reject_secrets(val)
        elif isinstance(obj, list):
            for val in obj:
                reject_secrets(val)
    reject_secrets(config)
    manifest = {
        "name": "garuda-chatgpt",
        "version": "0.1.0",
        "description": "Explore indexed software relationships and possible change impact in a demonstration repository.",
        "author": {"name": "Rohit Mishra", "url": "https://github.com/myshra777-ai"},
        "homepage": "https://getgaruda.in",
        "repository": "https://github.com/myshra777-ai/garuda",
        "license": "Apache-2.0",
        "skills": "./skills/",
        "mcpServers": "./.mcp.json",
        "interface": {
            "displayName": "Garuda",
            "shortDescription": "Understand software dependencies and change impact",
            "longDescription": "Explore a pre-indexed public demonstration repository using Garuda's code graph. Inspect symbols, direct dependencies and possible downstream effects. No code edits or private repository access.",
            "developerName": "Rohit Mishra",
            "category": "Developer Tools",
            "capabilities": ["Read"],
            "websiteURL": "https://getgaruda.in",
            "supportURL": https_url(a.support_url),
            "privacyPolicyURL": https_url(a.privacy_url),
            "termsOfServiceURL": https_url(a.terms_url),
            "logo": "./assets/garuda-logo.png",
        },
    }
    with ZipFile(a.output, "x", compression=ZIP_DEFLATED) as z:
        z.writestr(".codex-plugin/plugin.json", json.dumps(manifest, indent=2) + "\n")
        z.writestr(".mcp.json", json.dumps(config, indent=2) + "\n")
        z.write(ROOT / "assets/garuda-logo.png", "assets/garuda-logo.png")
        z.write(HERE / "skills/repository-exploration/SKILL.md", "skills/repository-exploration/SKILL.md")
    print("Draft package created; verify portal schema, server and review gates before submission.")

if __name__ == "__main__":
    main()
