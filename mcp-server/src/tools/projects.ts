import type { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { request } from "../client.js";

export function registerProjectTools(server: McpServer): void {
  server.tool(
    "list_projects",
    "List the logged-in user's ControlPlane projects, with their id and PocketBase backend URL.",
    {},
    async () => {
      const projects = await request("GET", "/api/projects");
      return { content: [{ type: "text" as const, text: JSON.stringify(projects, null, 2) }] };
    },
  );
}
