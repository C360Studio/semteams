import type { RequestHandler } from "./$types";
import { respond } from "$lib/server/work/respond";
import { getRuns } from "$lib/server/work/service";

// GET only (see ../../../../../portfolio/+server.ts).
export const GET: RequestHandler = async ({ locals, params }) =>
  respond(await getRuns(locals.caller, params.owner, params.repo, params.number));
