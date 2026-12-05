#!/usr/bin/env bash
# watch-ci.sh — block until the CI verdict of a review (or a branch) is known.
#
# Built for an AGENT to run as a background job: the process stays alive while CI
# runs and exits the moment the verdict exists, so the job notification IS the
# answer and nothing has to poll. It talks to the forge, not to a workflow file:
# gh for GitHub, glab for GitLab, detected from the origin remote.
#
# Usage:
#   scripts/watch-ci.sh [REVIEW] [flags]
#     REVIEW            PR number/MR iid, or a branch name. Default: the review of
#                       the current branch.
#     --repo OWNER/NAME repo to watch (default: the origin remote's)
#     --interval N      seconds between polls (default: 20)
#     --timeout N       give up after N seconds (default: 5400 = 90m)
#     --forge gh|glab   force the CLI instead of detecting it
#     --fail-fast       exit on the FIRST failing check instead of waiting for all
#
# Exit codes: 0 every check passed · 1 at least one failed · 2 could not watch
# (no forge CLI, no review found, timeout, unparseable output).
#
# Output: one line per failing check with its URL, then a verdict line, so a tail
# of the job log is enough to react.
set -uo pipefail

REVIEW=""
REPO=""
INTERVAL=20
TIMEOUT=5400
FORGE=""
FAIL_FAST=0

while [ $# -gt 0 ]; do
  case "$1" in
    --repo) REPO="${2:?--repo needs owner/name}"; shift 2 ;;
    --interval) INTERVAL="${2:?--interval needs a number}"; shift 2 ;;
    --timeout) TIMEOUT="${2:?--timeout needs a number}"; shift 2 ;;
    --forge) FORGE="${2:?--forge needs gh or glab}"; shift 2 ;;
    --fail-fast) FAIL_FAST=1; shift ;;
    -h|--help) sed -n '2,24p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    -*) echo "watch-ci: unknown flag $1" >&2; exit 2 ;;
    *) REVIEW="$1"; shift ;;
  esac
done

die() { echo "watch-ci: $*" >&2; exit 2; }

if [ -z "$FORGE" ]; then
  url="$(git remote get-url origin 2>/dev/null || true)"
  case "$url" in
    *github*) FORGE=gh ;;
    *gitlab*) FORGE=glab ;;
    *) die "cannot tell the forge from origin ($url); pass --forge gh|glab" ;;
  esac
fi
command -v "$FORGE" >/dev/null || die "$FORGE is not installed"

deadline=$(( $(date +%s) + TIMEOUT ))
seen=" "
verdict() { # verdict <exit-code> <message>
  echo "CI: $2"
  exit "$1"
}

# --- GitHub ---------------------------------------------------------------
gh_watch() {
  local target_args=()
  [ -n "$REVIEW" ] && target_args=("$REVIEW")
  [ -n "$REPO" ] && target_args+=(-R "$REPO")
  while :; do
    local out rc
    out="$(gh pr checks "${target_args[@]}" --json name,bucket,link 2>&1)"; rc=$?
    if [ $rc -ne 0 ] && [ $rc -ne 8 ]; then
      # 8 = checks still pending. Anything else is a real error: say it once and
      # retry (a transient API error must not read as a failure).
      echo "watch-ci: gh: $out" >&2
      [ "$(date +%s)" -ge "$deadline" ] && die "timed out waiting for gh"
      sleep "$INTERVAL"; continue
    fi
    local failed pending total
    failed="$(printf '%s' "$out" | jq -r '.[] | select(.bucket=="fail") | "\(.name)\t\(.link)"')"
    pending="$(printf '%s' "$out" | jq -r '[.[] | select(.bucket=="pending")] | length')"
    total="$(printf '%s' "$out" | jq -r 'length')"
    if [ -n "$failed" ]; then
      while IFS=$'\t' read -r name link; do
        [ -z "$name" ] && continue
        case "$seen" in *" $name "*) continue ;; esac
        seen="$seen$name "
        echo "FAIL $name $link"
      done <<< "$failed"
      [ "$FAIL_FAST" = "1" ] && verdict 1 "failed"
    fi
    if [ "$total" != "0" ] && [ "$pending" = "0" ]; then
      if printf '%s' "$out" | jq -e 'all(.[]; .bucket=="pass" or .bucket=="skipping")' >/dev/null; then
        verdict 0 "ok ($total checks)"
      fi
      verdict 1 "failed"
    fi
    [ "$total" = "0" ] && echo "watch-ci: no checks reported yet"
    [ "$(date +%s)" -ge "$deadline" ] && die "timed out after ${TIMEOUT}s"
    sleep "$INTERVAL"
  done
}

# --- GitLab ---------------------------------------------------------------
glab_watch() {
  local branch="$REVIEW"
  [ -z "$branch" ] && branch="$(git rev-parse --abbrev-ref HEAD)"
  while :; do
    local out rc status
    out="$(glab ci get --branch "$branch" --output json 2>&1)"; rc=$?
    if [ $rc -ne 0 ]; then
      echo "watch-ci: glab: $out" >&2
      [ "$(date +%s)" -ge "$deadline" ] && die "timed out waiting for glab"
      sleep "$INTERVAL"; continue
    fi
    status="$(printf '%s' "$out" | jq -r '.status // empty')"
    case "$status" in
      success|skipped) verdict 0 "ok (pipeline $status)" ;;
      failed|canceled) verdict 1 "pipeline $status" ;;
      "") die "glab returned no pipeline status for $branch" ;;
      *) echo "watch-ci: pipeline $status" ;;
    esac
    [ "$(date +%s)" -ge "$deadline" ] && die "timed out after ${TIMEOUT}s"
    sleep "$INTERVAL"
  done
}

case "$FORGE" in
  gh) gh_watch ;;
  glab) glab_watch ;;
  *) die "unknown forge $FORGE" ;;
esac
