# ControlPlane MCP server

Lets an AI coding assistant (Claude Code, Cursor, etc.) manage a ControlPlane project's PocketBase backend directly - create collections, insert/query/update/delete records - while you build the frontend, without ever touching PocketBase credentials or guessing an API convention.

## Setup

```bash
npm install
npm run build
```

Register it with your AI tool as an MCP server (stdio transport), pointing at `dist/index.js`, e.g. in Claude Code's MCP config:

```json
{
  "mcpServers": {
    "controlplane": {
      "command": "node",
      "args": ["/absolute/path/to/mcp-server/dist/index.js"]
    }
  }
}
```

## Usage

1. Call the `login` tool. It opens your browser to log into ControlPlane, then stores a session token at `~/.controlplane/credentials.json`.
2. Call `list_projects` to find your project's id.
3. Use `pb_list_collections`, `pb_create_collection`, `pb_list_records`, `pb_create_record`, `pb_update_record`, `pb_delete_record`, or the low-level `pb_request` escape hatch to manage that project's PocketBase backend.

Credentials are cached locally; `login` only needs to run again once the session expires (or when you pass `force: true`).
