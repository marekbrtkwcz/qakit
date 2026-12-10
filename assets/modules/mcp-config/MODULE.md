---
name: mcp-config
description: Starter .mcp.json configuration and skill wiring AI clients to the local qakit mcp stdio server.
---

Compatible with every preset. Seeds a project-level `.mcp.json` (used by Claude Code and
compatible MCP stdio clients; unmanaged so teams can add other MCP servers alongside `qakit`)
and installs the `qa-mcp-server` skill. For clients using a different config file
(e.g. Claude Desktop `claude_desktop_config.json` or Mistral Vibe `.vibe/config.toml`),
add the `qakit mcp` stdio command there.
