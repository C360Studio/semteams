#!/bin/bash
# A real-LLM /pulse run for #494, behind spend-guard.py. IT COSTS MONEY.
#   run-pulse.sh <run-id>        from the repository root; evidence in /tmp/<run-id>/
# Rehearse for free by setting UPSTREAM to a local mock LLM; that sets fake keys
# and leaves github_read on the mock server.
set -euo pipefail
RUN_ID=${1:?run id}
HERE=$(cd "$(dirname "$0")" && pwd)
OUT=/tmp/$RUN_ID
PORT=${GUARD_PORT:-18099}
CONFIG=pulse-guarded.gen.json
[ ! -e "$OUT" ] || { echo "$OUT exists; pick a new run id" >&2; exit 1; }
mkdir -p "$OUT"

GUARD=(--port "$PORT" --log "$OUT/spend.jsonl" --limit "${LIMIT_USD:-2.00}")
if [ -n "${UPSTREAM:-}" ]; then
  export GEMINI_API_KEY=rehearsal BRAVE_SEARCH_API_KEY=rehearsal
  unset SEMTEAMS_GITHUB_API_URL
  GUARD+=(--upstream "$UPSTREAM" --no-thinking-check)
else
  set -a; . "${ENV_FILE:?path to the .env with the keys}"; set +a
  export SEMTEAMS_GITHUB_API_URL=https://api.github.com
fi
export ANTHROPIC_API_KEY=  # no Claude fallback: every paid model call passes the guard
export DEBUG=1             # keep the stack up so the artifact can be copied

# The shipped config, with both Gemini endpoints pointed at the guard and output,
# thinking included, capped below Google's default 65,536 tokens. The cap makes a
# call's highest cost small enough to hold against the limit.
jq --arg url "http://host.docker.internal:$PORT" '
  .model_registry.endpoints["gemini-flash"] += {url: $url, max_output_tokens: 32768}
  | .model_registry.endpoints["gemini-pro"] += {url: $url, max_output_tokens: 16384}
' configs/flow-bootstrap.json > "configs/$CONFIG"

python3 "$HERE/spend-guard.py" "${GUARD[@]}" & GUARD_PID=$!
finish() {
  kill "$GUARD_PID" 2>/dev/null || true  # from here no model call can leave
  docker cp semteams-ui-agentic-backend:/artifacts "$OUT/artifacts" || true
  (unset DEBUG; task ui:test:e2e:agentic:cleanup) || true
  rm -f "configs/$CONFIG"
  echo "Files that contain a key (never commit these):"
  for key in "$GEMINI_API_KEY" "$BRAVE_SEARCH_API_KEY"; do grep -rlF -- "$key" "$OUT" || true; done | sort -u
  tail -1 "$OUT/spend.jsonl" || true
}
trap finish EXIT
sleep 1; kill -0 "$GUARD_PID"

task ui:test:e2e:agentic:smoke6:run RUN_ID="$RUN_ID" AGENTIC_CONFIG="$CONFIG" \
  PROMPT="${PROMPT:-/pulse Summarize what changed across semteams and semengine in the last 7 days.}"
