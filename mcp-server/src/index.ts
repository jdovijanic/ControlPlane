#!/usr/bin/env node
import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
import { registerLoginTool } from "./tools/login.js";
import { registerProjectTools } from "./tools/projects.js";
import { registerPocketBaseTools } from "./tools/pocketbase.js";

const server = new McpServer({ name: "controlplane", version: "0.1.0" });

registerLoginTool(server);
registerProjectTools(server);
registerPocketBaseTools(server);

const transport = new StdioServerTransport();
await server.connect(transport);
