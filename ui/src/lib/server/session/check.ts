// Asks the backend who is calling. The backend holds the sessions; this server
// keeps none and decides nothing about them.

import { env } from "$env/dynamic/private";
import { parseSessionAnswer } from "$lib/types/session";
import type { SessionAnswer } from "$lib/types/session";

export const SESSION_TIMEOUT_MS = 5000;
export const DEFAULT_BACKEND_HOST = "localhost:8080";

/** The person behind a request, and the cookie that proves it to the backend. */
export interface Caller {
  session: SessionAnswer;
  cookie: string;
}

export type SessionCheck =
  | { kind: "signed-in"; caller: Caller }
  | { kind: "signed-out" }
  | { kind: "failed"; reason: string };

export async function checkSession(cookie: string): Promise<SessionCheck> {
  const host = env.BACKEND_HOST?.trim() || DEFAULT_BACKEND_HOST;
  try {
    const response = await fetch(`http://${host}/auth/session`, {
      headers: { Accept: "application/json", cookie },
      signal: AbortSignal.timeout(SESSION_TIMEOUT_MS),
    });
    if (response.status === 401) return { kind: "signed-out" };
    if (!response.ok) return { kind: "failed", reason: `GET /auth/session answered ${response.status}` };
    const session = parseSessionAnswer(await response.json());
    return session
      ? { kind: "signed-in", caller: { session, cookie } }
      : { kind: "failed", reason: "GET /auth/session gave an answer with an unexpected shape" };
  } catch (err) {
    return { kind: "failed", reason: err instanceof Error ? err.message : String(err) };
  }
}
