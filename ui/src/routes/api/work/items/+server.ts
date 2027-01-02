import type { RequestHandler } from "./$types";
import { respond } from "$lib/server/work/respond";
import { getItems } from "$lib/server/work/service";

// GET only (see ../portfolio/+server.ts).
export const GET: RequestHandler = async ({ locals, url }) =>
  respond(await getItems(locals.caller, url.searchParams.get("repository")));
