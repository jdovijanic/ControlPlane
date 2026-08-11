import { exec } from "node:child_process";
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";

export interface Credentials {
  apiUrl: string;
  token: string;
  email: string;
}

function credentialsPath(): string {
  return path.join(os.homedir(), ".controlplane", "credentials.json");
}

export function readCredentials(): Credentials | null {
  const filePath = credentialsPath();
  if (!existsSync(filePath)) return null;
  try {
    return JSON.parse(readFileSync(filePath, "utf8"));
  } catch {
    return null;
  }
}

function writeCredentials(creds: Credentials): void {
  const filePath = credentialsPath();
  mkdirSync(path.dirname(filePath), { recursive: true });
  writeFileSync(filePath, JSON.stringify(creds, null, 2), { mode: 0o600 });
}

function openBrowser(url: string): void {
  const platform = process.platform;
  const command =
    platform === "win32"
      ? `start "" "${url}"`
      : platform === "darwin"
        ? `open "${url}"`
        : `xdg-open "${url}"`;
  exec(command, () => {
    // best-effort - if this fails, the caller already printed the URL to open manually
  });
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

// login runs the browser-based device flow: start a pending session on the
// go-worker backend, open the browser for the user to authenticate, then poll
// until they approve it there. Mirrors gh/supabase CLI login UX.
export async function login(apiUrl: string, onStatus: (message: string) => void): Promise<Credentials> {
  const startResponse = await fetch(`${apiUrl}/api/auth/cli/start`, { method: "POST" });
  if (!startResponse.ok) {
    throw new Error(`failed to start login: ${startResponse.status}`);
  }
  const { sessionId, browserUrl } = (await startResponse.json()) as {
    sessionId: string;
    browserUrl: string;
  };

  onStatus(`Opening browser to log in: ${browserUrl}`);
  openBrowser(browserUrl);

  const deadline = Date.now() + 5 * 60 * 1000;
  while (Date.now() < deadline) {
    const pollResponse = await fetch(`${apiUrl}/api/auth/cli/poll?sessionId=${sessionId}`);
    if (pollResponse.ok) {
      const payload = (await pollResponse.json()) as { status: string; token?: string };
      if (payload.status === "approved" && payload.token) {
        const meResponse = await fetch(`${apiUrl}/api/auth/me`, {
          headers: { Authorization: `Bearer ${payload.token}` },
        });
        const user = (await meResponse.json()) as { email: string };
        const creds: Credentials = { apiUrl, token: payload.token, email: user.email };
        writeCredentials(creds);
        return creds;
      }
    }
    await sleep(2000);
  }

  throw new Error("login timed out - please try again");
}
