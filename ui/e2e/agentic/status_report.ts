import { expect } from "@playwright/test";
import type { APIRequestContext } from "@playwright/test";

/**
 * The result both status report journeys must reach, however the report was
 * started: one run, completed, whose report cites GitHub evidence. It reads the
 * backend only and opens no page, so a UI redesign does not touch it.
 *
 * Fixture: test/fixtures/journeys/status-report.yaml, fresh storage.
 */

export type Loop = {
  loop_id: string;
  task_id: string;
  role?: string;
  state: string;
  result?: string;
};
export type Entry = {
  subject: string;
  message_type: string;
  raw_data?: {
    payload?: {
      task_id?: string;
      role?: string;
      prompt?: string;
      name?: string;
      loop_id?: string;
      error?: string;
      content?: string;
    };
  };
};
export type Triple = { subject: string; object: unknown };

export async function triples(
  request: APIRequestContext,
  predicate: string,
): Promise<Triple[]> {
  const resp = await request.get(
    `/graph/triples?predicate=${encodeURIComponent(predicate)}&limit=50`,
  );
  expect(resp.ok(), `GET /graph/triples?predicate=${predicate}`).toBe(true);
  return (await resp.json()) as Triple[];
}

// USD per 1M tokens: both endpoints of configs/e2e-flow-bootstrap.json.
const PRICES = { input: 1.5, cached: 0.075, output: 7.5 };

/** Every loop, spawned ones included, has the cost that its tokens give. */
async function expectEveryLoopPriced(
  request: APIRequestContext,
  loops: Loop[],
) {
  const factOf = async (predicate: string) => {
    const facts = await triples(request, predicate);
    return (l: Loop) =>
      Number(facts.find((t) => t.subject.endsWith(`.${l.loop_id}`))?.object);
  };
  // The last loop's facts can land just after its state does.
  await expect(async () => {
    const tokensIn = await factOf("agent.loop.tokens-in");
    const cachedIn = await factOf("agent.loop.tokens-cached-in");
    const tokensOut = await factOf("agent.loop.tokens-out");
    const cost = await factOf("agent.loop.cost-usd");
    for (const l of loops) {
      const name = `${l.role ?? "coordinator"} ${l.loop_id}`;
      expect(cachedIn(l), `cached input of ${name}`).toBeGreaterThan(0);
      expect(cost(l), `cost of ${name}`).toBeCloseTo(
        ((tokensIn(l) - cachedIn(l)) * PRICES.input +
          cachedIn(l) * PRICES.cached +
          tokensOut(l) * PRICES.output) /
          1_000_000,
        9,
      );
    }
  }).toPass({ timeout: 15_000 });
}

/** Waits up to timeoutMs for the run to end, then checks it and its report. */
export async function expectFinishedStatusReport(
  request: APIRequestContext,
  timeoutMs: number,
) {
  // The run completes only after reviewer approval (research/07 ->
  // agent-run/03), and the ops observer starts only once the run is terminal.
  let loops: Loop[] = [];
  await expect
    .poll(
      async () => {
        const resp = await request.get("/teams-dispatch/loops");
        if (!resp.ok()) return "loops unavailable";
        loops = (await resp.json()) as Loop[];
        return (
          loops.find((l) => l.role === "ops-chain-observer")?.state ??
          "no observer"
        );
      },
      {
        timeout: timeoutMs,
        message: "the status report run never reached a terminal phase",
      },
    )
    .toBe("complete");
  await expectEveryLoopPriced(request, loops);

  const runPhases = (await triples(request, "agent.run.phase")).filter((t) =>
    t.subject.includes(".chain.agent.execution."),
  );
  expect(
    runPhases.map((t) => t.object),
    "exactly one run, completed",
  ).toEqual(["completed"]);

  const logged = await request.get("/message-logger/entries?limit=1000");
  expect(logged.ok(), "GET /message-logger/entries").toBe(true);
  const entries = (await logged.json()) as Entry[];
  const toolResults = entries.filter((e) =>
    e.subject.startsWith("tool.result."),
  );

  const githubReads = toolResults.filter(
    (e) => e.raw_data?.payload?.name === "github_read",
  );
  expect(
    githubReads.length,
    "gather read GitHub evidence via github_read",
  ).toBeGreaterThanOrEqual(1);
  for (const r of githubReads)
    expect(r.raw_data?.payload?.error ?? "", "github_read error").toBe("");

  const synth = loops.filter(
    (l) => l.role === "researcher-research-synthesize",
  );
  expect(synth, "one synthesize loop").toHaveLength(1);
  const artifact = toolResults.filter(
    (e) =>
      e.raw_data?.payload?.name === "emit_research_artifact" &&
      e.raw_data?.payload?.loop_id === synth[0].loop_id,
  );
  expect(
    artifact,
    "the synthesize loop received one emit_research_artifact result",
  ).toHaveLength(1);
  const emitted = artifact[0].raw_data?.payload;
  expect(emitted?.error ?? "", "emit_research_artifact must succeed").toBe("");
  // Every actor needs a citation that matches a real tool result
  // (cmd/semteams/tools/emitartifact/derivation.go), but a report with no
  // actors also succeeds, so success alone does not show evidence.
  expect(
    (JSON.parse(emitted?.content ?? "{}") as { actors_count?: number })
      .actors_count ?? 0,
    "the report has at least one cited actor",
  ).toBeGreaterThan(0);

  const paths = await triples(request, "research.artifact.path");
  expect(
    paths.map((t) => t.subject.endsWith(`.${synth[0].loop_id}`)),
    "one report path, on the synthesize loop",
  ).toEqual([true]);
  expect(String(paths[0].object)).toMatch(
    /(?:^|\/)\.?artifacts\/research\/.+\.md$/,
  );

  return { loops, entries, runPhases, artifactPath: paths[0] };
}
