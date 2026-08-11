import { z } from "zod";
import type { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { backendRequest } from "../client.js";

function textResult(value: unknown) {
  return { content: [{ type: "text" as const, text: JSON.stringify(value, null, 2) }] };
}

const projectId = z.string().describe("The ControlPlane project id (from list_projects)");

export function registerPocketBaseTools(server: McpServer): void {
  server.tool(
    "pb_list_collections",
    "List all PocketBase collections (tables) in a project's backend.",
    { projectId },
    async ({ projectId }) => textResult(await backendRequest(projectId, "GET", "/api/collections")),
  );

  server.tool(
    "pb_create_collection",
    "Create a new PocketBase collection. `fields` follows PocketBase's own schema field shape, " +
      "e.g. [{name: 'title', type: 'text', required: true}]. type is usually 'base' (or 'auth' for a login-capable collection).",
    {
      projectId,
      name: z.string(),
      type: z.string().default("base"),
      fields: z.array(z.record(z.any())),
    },
    async ({ projectId, name, type, fields }) =>
      textResult(await backendRequest(projectId, "POST", "/api/collections", { name, type, fields })),
  );

  server.tool(
    "pb_update_collection",
    "Update an existing PocketBase collection's fields/rules by collection id or name.",
    { projectId, collection: z.string(), patch: z.record(z.any()) },
    async ({ projectId, collection, patch }) =>
      textResult(await backendRequest(projectId, "PATCH", `/api/collections/${collection}`, patch)),
  );

  server.tool(
    "pb_delete_collection",
    "Delete a PocketBase collection by id or name.",
    { projectId, collection: z.string() },
    async ({ projectId, collection }) =>
      textResult(await backendRequest(projectId, "DELETE", `/api/collections/${collection}`)),
  );

  server.tool(
    "pb_list_records",
    "List records in a PocketBase collection. Supports PocketBase's filter/sort/page query syntax.",
    {
      projectId,
      collection: z.string(),
      filter: z.string().optional(),
      sort: z.string().optional(),
      page: z.number().optional(),
      perPage: z.number().optional(),
    },
    async ({ projectId, collection, filter, sort, page, perPage }) => {
      const query = new URLSearchParams();
      if (filter) query.set("filter", filter);
      if (sort) query.set("sort", sort);
      if (page) query.set("page", String(page));
      if (perPage) query.set("perPage", String(perPage));
      const suffix = query.toString() ? `?${query.toString()}` : "";
      return textResult(await backendRequest(projectId, "GET", `/api/collections/${collection}/records${suffix}`));
    },
  );

  server.tool(
    "pb_create_record",
    "Create a record in a PocketBase collection.",
    { projectId, collection: z.string(), data: z.record(z.any()) },
    async ({ projectId, collection, data }) =>
      textResult(await backendRequest(projectId, "POST", `/api/collections/${collection}/records`, data)),
  );

  server.tool(
    "pb_update_record",
    "Update a record in a PocketBase collection by id.",
    { projectId, collection: z.string(), recordId: z.string(), data: z.record(z.any()) },
    async ({ projectId, collection, recordId, data }) =>
      textResult(await backendRequest(projectId, "PATCH", `/api/collections/${collection}/records/${recordId}`, data)),
  );

  server.tool(
    "pb_delete_record",
    "Delete a record from a PocketBase collection by id.",
    { projectId, collection: z.string(), recordId: z.string() },
    async ({ projectId, collection, recordId }) =>
      textResult(await backendRequest(projectId, "DELETE", `/api/collections/${collection}/records/${recordId}`)),
  );

  server.tool(
    "pb_request",
    "Low-level escape hatch: make an arbitrary request to a project's PocketBase REST API " +
      "(https://pocketbase.io/docs/api-records/ etc.) for anything not covered by the other pb_* tools " +
      "- e.g. auth collection management, file fields. `path` is relative, e.g. '/api/collections/users/records'.",
    {
      projectId,
      method: z.enum(["GET", "POST", "PATCH", "DELETE"]),
      path: z.string(),
      body: z.record(z.any()).optional(),
    },
    async ({ projectId, method, path, body }) => textResult(await backendRequest(projectId, method, path, body)),
  );
}
