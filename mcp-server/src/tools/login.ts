import { z } from "zod";
import type { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { login, readCredentials } from "../auth.js";

const DEFAULT_API_URL = "http://127.0.0.1:5035";

export function registerLoginTool(server: McpServer): void {
  server.tool(
    "login",
    "Log in to ControlPlane. Opens a browser window for the user to authenticate, then stores a session " +
      "token locally. Must be called (and succeed) before any other ControlPlane tool.",
    {
      apiUrl: z.string().optional().describe(`ControlPlane API URL (default: ${DEFAULT_API_URL})`),
      force: z.boolean().optional().describe("Re-login even if a valid session is already cached"),
    },
    async ({ apiUrl, force }) => {
      const existing = readCredentials();
      if (existing && !force) {
        return {
          content: [
            {
              type: "text" as const,
              text: `Already logged in as ${existing.email} (${existing.apiUrl}). Pass force: true to re-login.`,
            },
          ],
        };
      }

      const statusMessages: string[] = [];
      const creds = await login(apiUrl || DEFAULT_API_URL, (message) => statusMessages.push(message));

      return {
        content: [
          { type: "text" as const, text: [...statusMessages, `Logged in as ${creds.email}.`].join("\n") },
        ],
      };
    },
  );
}
