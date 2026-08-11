import { readCredentials } from "./auth.js";

// Thin HTTP client for the go-worker API. Every call re-reads credentials
// from disk (cheap, and picks up a fresh login without restarting the MCP
// server process) and surfaces a clear "run login again" message on 401
// instead of a raw fetch error.
export async function request(method: string, path: string, body?: unknown): Promise<unknown> {
  const creds = readCredentials();
  if (!creds) {
    throw new Error("not logged in - run the 'login' tool first");
  }

  const response = await fetch(`${creds.apiUrl}${path}`, {
    method,
    headers: {
      Authorization: `Bearer ${creds.token}`,
      ...(body ? { "Content-Type": "application/json" } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
  });

  if (response.status === 401) {
    throw new Error("session expired or invalid - run the 'login' tool again");
  }

  const text = await response.text();
  const parsed = text ? JSON.parse(text) : {};

  if (!response.ok) {
    const message = typeof parsed?.message === "string" ? parsed.message : `request failed: ${response.status}`;
    throw new Error(message);
  }

  return parsed;
}

// backendRequest talks to a specific project's proxied PocketBase API
// (go-worker's /api/projects/{id}/backend/{rest} generic proxy).
export function backendRequest(projectId: string, method: string, pbPath: string, body?: unknown): Promise<unknown> {
  const rest = pbPath.replace(/^\/+/, "");
  return request(method, `/api/projects/${projectId}/backend/${rest}`, body);
}
