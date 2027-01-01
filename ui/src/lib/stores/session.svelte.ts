// Who is signed in, as the backend answers it. The UI holds no proof of its own:
// the session cookie is one that scripts cannot read.

import { includesRole, parseSessionAnswer } from "$lib/types/session";
import type { Role, SessionAnswer } from "$lib/types/session";

const SESSION_URL = "/auth/session";
const LOGOUT_URL = "/auth/logout";

/**
 * checking    — no answer yet
 * signed-in   — `person` and the roles are known
 * signed-out  — the backend says there is no session
 * unavailable — the backend could not be asked
 */
export type SessionPhase = "checking" | "signed-in" | "signed-out" | "unavailable";

function createSessionStore() {
  let phase = $state<SessionPhase>("checking");
  let answer = $state.raw<SessionAnswer | null>(null);
  let signOutFailed = $state(false);
  // Whose data this tab may hold, kept after the session ends.
  let lastPerson = "";
  // An answer counts only if nothing newer was asked or decided meanwhile.
  let asked = 0;

  function end(): void {
    asked++;
    phase = "signed-out";
    answer = null;
    signOutFailed = false;
  }

  function accept(next: SessionAnswer): void {
    // Another person signed in from another tab. What this tab has loaded was
    // for the earlier person, so start again.
    if (lastPerson && lastPerson !== next.person.id) {
      location.reload();
      return;
    }
    lastPerson = next.person.id;
    answer = next;
    phase = "signed-in";
  }

  async function check(): Promise<void> {
    const mine = ++asked;
    try {
      const response = await fetch(SESSION_URL, { headers: { Accept: "application/json" } });
      const next = response.ok ? parseSessionAnswer(await response.json()) : null;
      if (mine !== asked) return;
      if (response.status === 401) return end();
      if (next) return accept(next);
    } catch {
      // No usable answer; handled below.
    }
    if (mine !== asked) return;
    // A backend that is briefly away says nothing about the session, so someone
    // who is signed in keeps working. Every request is still checked there.
    if (phase !== "signed-in") phase = "unavailable";
  }

  return {
    get phase() {
      return phase;
    },
    get person() {
      return answer?.person ?? null;
    },
    /** True when sign-in is switched off and everyone is one local person. */
    get signInOff() {
      return answer?.sign_in === "off";
    },
    get signOutFailed() {
      return signOutFailed;
    },

    /** Whether the person has this role, or a higher one, on all programs. */
    allows(need: Role): boolean {
      return includesRole(answer?.all_programs, need);
    },

    check,

    async signOut(): Promise<void> {
      signOutFailed = false;
      try {
        const response = await fetch(LOGOUT_URL, { method: "POST" });
        if (response.ok) return end();
      } catch {
        // Handled below: the session may still be open, so say so.
      }
      signOutFailed = true;
    },

    /**
     * Ends the session here as soon as any request to this site is answered 401,
     * and asks again when the person comes back to the tab. Returns the undo.
     *
     * Requests start in many places, so this wraps `window.fetch` once instead of
     * asking every caller to remember it. A live stream does not go through fetch,
     * but runStatus polls beside it and finds the 401 within seconds.
     */
    watch(): () => void {
      const original = window.fetch;
      const watched: typeof fetch = async (input, init) => {
        const response = await original.call(window, input, init);
        if (response.status === 401 && sameSite(input)) end();
        return response;
      };
      const returned = () => {
        if (document.visibilityState === "visible") void check();
      };
      window.fetch = watched;
      document.addEventListener("visibilitychange", returned);
      return () => {
        if (window.fetch === watched) window.fetch = original;
        document.removeEventListener("visibilitychange", returned);
      };
    },
  };
}

function sameSite(input: Parameters<typeof fetch>[0]): boolean {
  const target = input instanceof Request ? input.url : String(input);
  return new URL(target, location.href).origin === location.origin;
}

export const session = createSessionStore();
