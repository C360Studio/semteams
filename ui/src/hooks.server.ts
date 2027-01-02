import { json } from "@sveltejs/kit";
import type { Handle, HandleFetch } from "@sveltejs/kit";
import { env } from "$env/dynamic/private";
import { checkSession } from "$lib/server/session/check";

const noStore = { "Cache-Control": "no-store" };

/**
 * Checks the caller's session before any /api/* route runs. Pages need none:
 * they are empty shells that hold no data.
 *
 * It reads the matched route, not the address: an address can spell "api" with
 * percent escapes and still match.
 */
export const handle: Handle = async ({ event, resolve }) => {
  if (!event.route.id?.startsWith("/api/")) return resolve(event);

  const check = await checkSession(event.request.headers.get("cookie") ?? "");
  if (check.kind === "signed-out") {
    return json({ code: "NOT_SIGNED_IN", error: "not signed in" }, { status: 401, headers: noStore });
  }
  if (check.kind === "failed") {
    console.error(`[session] the session could not be checked: ${check.reason}`);
    return json(
      { code: "SESSION_CHECK_FAILED", error: "SemTeams could not check who is signed in" },
      { status: 503, headers: noStore },
    );
  }
  event.locals.caller = check.caller;
  return resolve(event);
};

/**
 * Transform fetch requests during SSR to use backend service URL.
 * Only applies when running in Docker (BACKEND_HOST is set). The backend is
 * another host to SvelteKit, so the caller's cookie is passed on here; a
 * request that was for another site keeps its address and gets no cookie.
 *
 * When running E2E tests, SSR is disabled via +layout.ts,
 * so client-side fetches use the Vite proxy instead.
 */
export const handleFetch: HandleFetch = async ({ event, request, fetch }) => {
  const url = new URL(request.url);
  const startTime = Date.now();

  // Transform relative backend API URLs to use backend service
  if (
    url.origin === event.url.origin &&
    (url.pathname.startsWith("/flowbuilder") ||
      url.pathname.startsWith("/components") ||
      url.pathname.startsWith("/health") ||
      url.pathname.startsWith("/graphql"))
  ) {
    // BACKEND_HOST is set in docker-compose.dev.yml (e.g., "backend:8080")
    // If not set, we're probably in E2E tests (which disable SSR anyway)
    const backendHost = env.BACKEND_HOST;

    if (backendHost) {
      url.protocol = "http:";
      url.host = backendHost;

      console.log(
        `[handleFetch] Transforming ${request.method} ${request.url} → ${url.toString()}`,
      );

      const headers = new Headers(request.headers);
      const cookie = event.request.headers.get("cookie");
      if (cookie) headers.set("cookie", cookie);
      const modifiedRequest = new Request(url.toString(), {
        method: request.method,
        headers,
        body: request.body,
        // @ts-expect-error - duplex is valid but not in TypeScript types yet
        duplex: "half",
      });

      const response = await fetch(modifiedRequest);
      const elapsed = Date.now() - startTime;
      console.log(
        `[handleFetch] ${request.method} ${url.pathname} completed in ${elapsed}ms (status: ${response.status})`,
      );
      return response;
    }
  }

  // All other requests pass through unchanged
  return fetch(request);
};
