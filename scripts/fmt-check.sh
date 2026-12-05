#!/usr/bin/env bash
# fmt-check.sh — formatting only: no network, no typecheck, no module download.
#
# One second, which is why it runs FIRST in `make check`, `make pre-push` and the CI
# `Lint` job: a formatting break gets named before the linter's slower failure, and a
# linter, toolchain or network break cannot hide it.
#
# Scope: tracked AND untracked Go files, minus what .gitignore excludes (.worktrees/
# included), so a file that is not staged yet is still judged.
#
# Usage: scripts/fmt-check.sh
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

gofmt_bin="$(command -v gofmt || true)"
if [ -z "$gofmt_bin" ]; then
  # Same toolchain resolution as the Makefile: the go on PATH is not necessarily the
  # project one (.mise.toml decides), and GOROOT is cleared because a stale one can
  # disagree with the binary.
  go_bin="$(mise which go 2>/dev/null || command -v go || true)"
  [ -n "$go_bin" ] || { echo "fmt-check: no go toolchain" >&2; exit 1; }
  gofmt_bin="$(env -u GOROOT "$go_bin" env GOROOT)/bin/gofmt"
fi
[ -x "$gofmt_bin" ] || { echo "fmt-check: no gofmt at '$gofmt_bin'" >&2; exit 1; }

mapfile -t files < <(git ls-files -co --exclude-standard '*.go')
if [ "${#files[@]}" -eq 0 ]; then
  echo "fmt-check: no Go files"
  exit 0
fi

bad="$("$gofmt_bin" -l "${files[@]}")"
if [ -n "$bad" ]; then
  echo "fmt-check: gofmt needed on:" >&2
  echo "$bad" >&2
  exit 1
fi
echo "fmt-check: clean (${#files[@]} files)"
