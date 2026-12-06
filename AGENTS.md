# AGENTS.md — vroom

## Crucial step after any code change

**Deploy the binary** (tests/smoke with `go run` do not update the
installed one; the user runs the binary from `~/.local/bin`, not the repo):

```bash
make install
```

`make install` **verifies** that the deployed binary carries the revision
stamp that was just compiled, and **aborts if not**. Do not use
`go build -o ~/.local/bin/vroom` by hand: without that check nothing distinguishes
the old binary from the new one, and a wrong revision has already been deployed
without anyone noticing. Reason in the `Makefile` (`install`), along with the
measurement that supports it.

Without this step, any verification the user does on the TUI uses the
old version. Run it ALWAYS at the end of a code task, after
verification (`make check`).

## New feature → docs/FEATURES.md + skill

Any **new feature** — and any user-visible change to an existing one — must be
documented in `docs/FEATURES.md` **in the same change**: add or update its entry with
what it does and how it is triggered (key, flag or command). A feature that is
not in `docs/FEATURES.md` does not exist for the next reader. Keep it a concise
inventory, not a tutorial: the details live in `README.md` and `docs/adr/`.

The same change must also update the global skill
**`~/.agents/skills/vroom/SKILL.md`** — trigger, commands/flags, JSON shapes,
`.vroom.toml` keys and TUI behavior that changed. The skill is the runtime
contract agents load before working on vroom; a feature absent from it does not
exist for them.

## CI and `main` protection

One workflow, three required checks: `Lint`, `Test` and `Mutation`. No `paths`
filters (a skipped workflow leaves its required checks stuck pending and blocks
every PR that skips it).

### `CI` (`.github/workflows/ci.yml`) — every branch push, every PR

The only CI file. `on: push: branches: ['**']` plus `pull_request`, so a commit
pushed to a branch with no PR gets the same signal as one with a PR; `Mutation` is
the only stage gated by the event (`if: pull_request && !draft`). `concurrency`
groups by **branch** (`head_ref || ref`), so the push event and the PR event of the
same branch cancel each other; `main` is exempt from cancellation.

- **`Lint`**: `make fmt-check` first (one second, no network, no typecheck),
  then `make lint` → golangci-lint **v2.13.2** (pinned in the `Makefile`; the
  enabled set is the family's `.golangci.yml`). Formatting is a separate command
  so a broken format is named before the linter can fail for an unrelated reason,
  and a toolchain break cannot hide it.
- **`Vuln`**: `make vuln` → govulncheck **v1.1.4** (pinned in the `Makefile`),
  in its **own job and not a required check**: it reaches the vulnerability database
  over the network, and a database outage must not red the gate nor hide the format
  result.
- **`Test`**, in this order (cost order, fail fast):
  1. **fd**: the scanner prefers `fd --hidden` and the scanner tests assume it
     exists. The runner has none (Debian ships `fdfind`), so a pinned static musl
     build is cached with `actions/cache` and verified against a self-pinned
     sha256 — never an apt install, never a silent WalkDir fallback.
  2. **`make build`** first: `bin/vroom`. Everything downstream tests that file,
     so a green `Test` means the artifact works, not merely that the sources
     compile.
  3. `go test -race -short -count=1 -covermode=atomic -coverprofile=coverage.out
     ./...` — **units only**. `-short` is the suite's own line: every test that
     spawns a real process, opens a real port or needs portless skips itself under
     it. Real infrastructure is slow and lives in CD, never here.
  4. **Coverage gate** → `scripts/diff-coverage.sh`: the change's **diff at 100%**
     against the merge-base (`fetch-depth: 0`). The project total is printed as
     information; **there is no floor on it** (`scripts/coverage-floor` is gone on
     purpose: it goes stale and fails green trees).
  5. **Upload artifact** `vroom-bin` (`bin/vroom`), which `release.yml` promotes.

### `CD` — two channels, one promotion path

Real infrastructure is slow, so it never runs in CI. Both channels promote the
artifact CI built (never a rebuild) and both pass the same real-infra gate first.

- **stable** — `push: tags: ['v*']` in `.github/workflows/release.yml`:
  `Promote` then `InfraIntegration` then **`Release`**. Owns "latest" and the
  version number. A duplicate tag is a **red**: published versions are immutable.
- **continuous** — every push to `main`, in `.github/workflows/cd-main.yml`:
  **`InfraGate`** then **`Publish`**. Triggered by `workflow_run: [CI] completed`,
  not by the push, because a push-triggered job starts at the same second as CI and
  asks for an artifact that does not exist yet. Publishes
  `v0.0.0-pre.<commit date>.<sha7>` targeting the commit, marked
  `--prerelease --latest=false`: every commit is installable, none becomes "latest".
  A repeat of the same commit is a **green skip**.

The gate, in both channels, is `scripts/cd-infra.sh` inside `archlinux:latest`:
the whole suite with no `-short`, `scripts/smoke.sh` on the promoted binary, and
both real-infra lanes (`internal/e2e` and `internal/portless`) against a real
`portless@0.15.6`. `VROOM_BIN` points every check at the promoted artifact.

Locally the same evidence is one command: `make test-integration` (both real lanes).

### `Mutation` — a job of `ci.yml`, non-draft PRs only

Runs on non-draft PRs. The job always reports — no `needs:`, no
`continue-on-error`, the only `if:` is the event gate — which is what makes it a
required check.

- **Where the decision lives**: `scripts/mutate.sh` measures AND decides in one
  step (`scripts/mutate.sh --diff --ci --summary …`); the workflow only brings
  paths, refs and budget. *"Could not measure"* is a red, never a green, and a
  red says how to fix it in the step summary.
- **Budget** (mandatory under `--ci`, asserted at startup):
  `2*CAP < STALL < CEILING`, `CEILING + SETUP_RESERVE < JOB_CEILING` →
  `180s · 4 workers · 8m · 13m · +600s · 25m`.
- **Where it runs**: the gate is CI (the `Mutation` job above). Locally it is
  never automatic: run it manually, only when needed, with `make mutate`
  (whole module) and `make mutate-diff` (the diff against `MUTATE_BASE`), same
  wiring as CI. `make coverage-check` is the local equivalent of the coverage
  gate.
- **Two counts, and they are different numbers**: `WATCH_LINES` (every mutant
  considered = the supervisor's denominator) and `EXPECTED_MEASURED` (in-scope
  `RUNNABLE` only = what the verdict compares against the report's
  `mutants_total`, which is `killed + lived + notViable`). `SKIPPED` leaves the
  scope and `NOT COVERED` sits in no cover block (Go cover starts a case
  clause after the colon), so neither can be measured and neither belongs in
  the denominator; the exclusion and its reason are published by the verdict.
- The gitconfig is neutralised (`GIT_CONFIG_GLOBAL`/`GIT_CONFIG_SYSTEM` →
  `/dev/null`, `GIT_CONFIG_NOSYSTEM=1`): gremlins computes its `--diff` ranges
  with a plain `git diff` run with the AMBIENT config, so a dev's
  `diff.algorithm`/`diff.interhunkcontext` would make the local loop measure a
  different mutant set than CI's defaults. Hermetic by construction.
- **Scope and the one vroom-specific flag**: `MUTATE_EXCLUDE` lives in the
  `Makefile` (`\.worktrees/` and `internal/testutil/`) and `scripts/mutate.sh`
  reads it from there, so local and CI gate the same set. `mutate.sh` ALSO exports
  `GOFLAGS=-exec=setsid`, because `internal/process` stops services with
  `kill(-pgid, …)` and the `CONDITIONALS_BOUNDARY` mutant of `pgid > 0` turns the
  suite's own `Stop(StopSpec{Pgid: 0})` into `kill(-0)`: SIGTERM to the whole
  process group, which under gremlins IS gremlins — it traps the first signal,
  closes its channel and panics on the second (`exit 2`, "no measurement"). Each
  test binary in its own session keeps that blast radius inside the session.
  **Do not drop the flag**: 3/3 whole-module runs died without it; the whole suite
  measured with it gives the same results (3173/3173, same exit codes, no cost).
- **Files that make the gate possible** (all committed):
  `.mutation-allowlist` (survivors accepted **by line**; missing = red with the
  command to seed it), `.mutation-timeouts` (`<file> <ceiling>` for mutants that
  expired and were never tested), `scripts/watchdog.sh` + `scripts/watchdog_test.sh`
  (vendored frozen copy) and `scripts/mutate_test.sh` (the gate's red paths, ~1s,
  run as the `Shell suites` CI step).

### Release channels — the two, and only the two

| Channel | Trigger | Version | Owns "latest" |
|---|---|---|---|
| stable | a `v*` tag | the tag | yes |
| continuous | every push to `main` | `v0.0.0-pre.<commit date>.<sha7>` | never |

Both channels promote the artifact of the CI run for that commit (never a rebuild),
package `vroom_<version>_linux_amd64.tar.gz` + `checksums.txt`, and refuse to
publish when any of these is false:

1. the commit is reachable from the default branch (a tag must be; a `main` push is);
2. a **successful** `CI` push run exists for that commit **and its artifact is still
   downloadable** (retention is 30 days, which is why publication does not wait);
3. the downloaded binary's `vcs.revision` equals the commit.

Then the two differ in exactly two places:
- stable: no release with that name may exist (a duplicate tag is a **red**; a
  published version is immutable), and it publishes with `--verify-tag
  --generate-notes`.
- continuous: a duplicate version is a **green skip** — the same commit is the same
  version — and it publishes targeting the commit as `--prerelease --latest=false`
  (no generated notes: the diff of a single commit is noise).

Only linux/amd64 is published on either channel: it is the artifact CI tested.
Other targets would be untested cross-builds and stay out until a per-target CI
build exists.

Rollback is a binary swap, not a rebuild: download that version's tarball, verify
`checksums.txt`, `install -m 0755 vroom ~/.local/bin/vroom`. `make install`
cannot do it: it builds from the checkout and aborts unless the stamp equals
`git rev-parse HEAD`. A bad continuous build rolls back to the previous stable
tag. No release is ever deleted or rewritten, so every version stays a rollback
target. UAT/exploratory is the user running the TUI on the binary — declared here,
not automated.

### Rules for the `main` branch

Ruleset **`protect-main`**, reproducible with `scripts/setup-repo-protection.sh`:

- Merge **only via PR**, with `Lint`, `Test` and `Mutation` green; force-push and
  deletion of `main` blocked. `Build` is **not** a check and must never become one:
  it is a step of `Test` (a required context named after a job that does not exist
  deadlocks every PR).
- **Admin bypass** exists and is **deliberate** (approved by the user): an
  admin *could* push directly, but the working intention is always the
  PR path. No non-admin actor can do it.
- `delete_branch_on_merge=true`: GitHub deletes the remote branch on merge.

Before a merge: verify that the `push` run on `main` stayed green and that the
README badge reports `passing` (the badge caches for a few seconds).

### Local parity

- **`make check`** — fmt-check + build + lint + the whole suite + acceptance smoke. The
  minimum before answering.
- **`make pre-push`** — the commit stage in the same order as `ci.yml`
  (fmt-check → build → compile gate → lint → suite **once** with `-race` and the coverage
  profile → smoke → diff coverage). Use it before a push.
- **`make init`** — one idempotent setup for a fresh clone: hook wiring plus a
  check for `git`, `go`, `jq` and the `fd` runtime dependency. The logic lives
  in `scripts/init.sh`.
- **`make hooks`** — just `git config core.hooksPath .githooks`. `.githooks/pre-commit`
  is seconds (gofmt on staged files + `go vet`); `.githooks/pre-push` is opt-in
  per clone (`git config hooks.prepush true`, or `PREPUSH=1 git push` once) and
  calls `make pre-push`, never a second list of checks. `but commit` does not fire
  pre-commit and CI is the authority either way.

### Waiting for CI

`make watch-ci` (or `scripts/watch-ci.sh [PR|branch]`) blocks until the forge
reports a verdict: **0** green, **1** red (with `FAIL <check> <url>`), **2** could
not watch. Run it as a background job — the notification is the verdict. Never
`sleep` + `gh pr checks`: runs go stale after a force-push.
