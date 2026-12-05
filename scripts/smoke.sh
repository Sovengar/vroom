#!/usr/bin/env bash
# Acceptance smoke test for the built artifact.
#
# This is the acceptance stage of the pipeline: it runs the REAL binary (not the
# sources) against a throwaway XDG tree and asserts the CLI contract twice -- once
# as a happy path, once as a negative path. Seconds, not minutes, on purpose: a CLI
# has no browser journeys to walk.
#
# The service it starts is `sleep`, so nothing here needs a port, a database or
# the network; what it proves is the part that matters: a start is visible to a
# DIFFERENT process, and a stop takes it away again.
#
# Usage: scripts/smoke.sh [path-to-binary]   (default: bin/vroom)
set -euo pipefail

BIN="${1:-bin/vroom}"
case "$BIN" in
  /*) ;;
  *) BIN="$PWD/$BIN" ;;
esac
[ -x "$BIN" ] || { echo "smoke: not an executable: $BIN" >&2; exit 1; }

command -v jq >/dev/null || { echo "smoke: jq is required" >&2; exit 1; }

ROOT="$(mktemp -d)"
trap 'rm -rf "$ROOT"' EXIT
# Hermetic: no real config, state or logs can leak in.
export XDG_CONFIG_HOME="$ROOT/config" XDG_DATA_HOME="$ROOT/data" XDG_STATE_HOME="$ROOT/state"
export HOME="$ROOT/home"
mkdir -p "$HOME"

fail() { echo "smoke: FAIL: $*" >&2; exit 1; }
ok()   { echo "smoke: ok: $*"; }

# jqe <json> <jq-filter> <what>: assert on JSON without exporting temp files.
jqe() {
  printf '%s' "$1" | jq -e "$2" >/dev/null 2>&1 || fail "$3 (filter: $2)"
}

# --- fixture ----------------------------------------------------------------
PROJ="$ROOT/proj"
mkdir -p "$PROJ"
cat > "$PROJ/.vroom.toml" <<'TOML'
name = "smoke"
commands.start.run = "sleep 120"
commands.build.run = "echo built"
port = 0
url_generation = "none"
TOML

# The scan is rooted at the working directory and walks down: run every command
# from the fixture so the repository's own playground manifests cannot leak in.
cd "$PROJ"

# --- happy path -------------------------------------------------------------
# The scan finds the manifest with no state of its own and no config file.
out="$("$BIN" list)" || fail "list exited non-zero"
jqe "$out" '.projects | length == 1' "list did not find the one manifest"
jqe "$out" '.projects[0].status == "stopped"' "a fresh project is not stopped"
jqe "$out" '.projects[0].commands.start.run == "sleep 120"' "list did not return the manifest command"
ok "scanned the manifest and reported it stopped"

out="$("$BIN" build smoke)" || fail "build exited non-zero"
jqe "$out" '.ok == true' "build did not return ok"
ok "ran the manifest build command"

out="$("$BIN" start smoke)" || fail "start exited non-zero"
jqe "$out" '.ok == true' "start did not return ok"
pid="$(printf '%s' "$out" | jq -r '.pid')"
[ -n "$pid" ] && [ "$pid" != "null" ] || fail "start returned no pid"
ok "started the service (pid $pid)"

# A separate process must see it: proves the state persists, not just that it kept
# it in memory.
out="$("$BIN" list)" || fail "list exited non-zero after start"
jqe "$out" '.projects[0].status == "running"' "the service is not running after start"
jqe "$out" ".projects[0].pid == $pid" "the reported pid is not the one list shows"
ok "read the running state back from disk"

out="$("$BIN" logs smoke --tail 5)" || fail "logs exited non-zero"
ok "read the logs of the running service"

"$BIN" stop smoke >/dev/null || fail "stop exited non-zero"
out="$("$BIN" list)" || fail "list exited non-zero after stop"
jqe "$out" '.projects[0].status == "stopped"' "the service is still running after stop"
if kill -0 "$pid" 2>/dev/null; then fail "pid $pid survived stop"; fi
ok "stopped it and the process is gone"


# --- negative path ----------------------------------------------------------
# An error must be a non-zero exit, never a silent success.
if "$BIN" start does-not-exist >/dev/null 2>&1; then fail "start on a missing project succeeded"; fi
if "$BIN" stop does-not-exist >/dev/null 2>&1; then fail "stop on a missing project succeeded"; fi
if "$BIN" build does-not-exist >/dev/null 2>&1; then fail "build on a missing project succeeded"; fi
ok "errors exit non-zero"

echo "smoke: PASS ($BIN)"
