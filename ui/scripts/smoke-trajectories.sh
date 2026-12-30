#!/usr/bin/env bash
# Trajectory evidence for the real-LLM smokes (ui/Taskfile.yml smoke7:capture
# and smoke7:wedge-report). test/contract/smoke_trajectories_test.go runs it
# against gateway page fixtures, because no gate runs the paid smokes.
#
# Usage:
#   smoke-trajectories.sh capture <base-url> <out-dir>
#     Fetch every loop in <out-dir>/loops.json into trajectory-<loop_id>.json.
#     Best-effort: a failed loop warns on stderr and never fails the command.
#   smoke-trajectories.sh terminal <trajectory-file>
#     Print one loop's last tool call. Gateway facts carry no tool arguments;
#     files saved before the gateway existed are still read (see terminal).
set -uo pipefail

# The responder refuses a larger limit (maxTrajectoryQueryLimit,
# internal/agentic/loop/trajectory_reader.go).
PAGE_LIMIT=256

# fetch_loop writes the gateway's pages unmodified, one after another. A page
# that fails leaves the earlier ones, whose last next_cursor marks the gap.
fetch_loop() {
  local base="$1" loop_id="$2" out="$3" cursor="" url page
  rm -f "$out"
  while :; do
    url="${base}/trajectory-gateway/trajectories/${loop_id}?limit=${PAGE_LIMIT}"
    [ -z "$cursor" ] || url="${url}&cursor=${cursor}"
    page=$(curl -sf "$url") || return 1
    cursor=$(jq -r 'if (.facts | type) == "array" then .next_cursor // "" else error("not a trajectory page") end' \
      <<<"$page" 2>/dev/null) || return 1
    printf '%s\n' "$page" >>"$out"
    [ -n "$cursor" ] || return 0
  done
}

capture() {
  local base="$1" out_dir="$2" loop_id
  jq -r '.[].loop_id // empty' "${out_dir}/loops.json" | while read -r loop_id; do
    fetch_loop "$base" "$loop_id" "${out_dir}/trajectory-${loop_id}.json" \
      || echo "warn: trajectory fetch failed for ${loop_id}" >&2
  done
  return 0
}

# terminal also reads the two formats earlier captures left on disk, so a report
# can be rerun over them: one object with .steps[], whose tool calls do carry
# arguments, and one GraphQL answer wrapping a page in .data.trajectory.
terminal() {
  jq -rs '
    if length == 0 then error("no pages")
    elif length == 1 and (.[0] | has("steps")) then
      ([(.[0].steps // [])[] | select(.step_type == "tool_call")] | last) as $last
      | if $last == null then "(no tool calls)"
        elif $last.tool_arguments.action != null then "\($last.tool_name)(action=\($last.tool_arguments.action))"
        else $last.tool_name end
    else
      map(.data.trajectory // .)
      | ([.[].facts[] | select(.kind == "tool.requested" or .kind == "tool.completed")] | last) as $last
      | (if $last == null then "(no tool calls)"
         else "\($last.tool_preview // "unknown")(status=\($last.status // "unknown"), args unavailable)" end)
        + (if (last.next_cursor // "") != "" then " [partial trajectory]" else "" end)
    end
  ' "$1" 2>/dev/null || echo "(no trajectory)"
}

case "${1:-}:$#" in
  capture:3) capture "$2" "$3" ;;
  terminal:2) terminal "$2" ;;
  *)
    echo "usage: $0 capture <base-url> <out-dir> | terminal <trajectory-file>" >&2
    exit 2
    ;;
esac
