---
name: vroom
description: "Trigger: vroom, local services, project daemon, service logs, orchestration stack, .vroom.toml, or vroom status. Operates and configures vroom."
---

## Activation Contract

Load for vroom services, stacks, lifecycle, logs, status, or `.vroom.toml`.

## Hard Rules

- CLI commands emit JSON. Preserve JSON errors and do not parse TUI prose.
- Resolve ambiguous projects with `--path`.
- Inspect state before starting or stopping a service.
- `start` is daemonized; `build` and `install` are synchronous jobs.

## Execution Steps

1. Run `vroom list` or `vroom status`.
2. Run `start`, `stop`, `build`, `install`, `logs`, or `launch` with explicit target.
3. Use `--path` for duplicate worktrees.
4. Report command, project path, JSON result, route, and warnings.

## Config File

`~/.config/vroom/config.toml` (`$XDG_CONFIG_HOME` honoured, `$VROOM_CONFIG` overrides).
Keys: `[ask]` (launcher/direction/target/prompt/agents), `[scanner]` (`root`, `depth`), `[proxy]` (`engine`, `autostart`, `start_args`), `[keybindings]`, `[repos]`.

- `[repos."<absolute dir>"]` is a WHOLE manifest (same keys as `.vroom.toml`:
  `name`, `port`, `primary_group`, `secondary_group`, `url_generation`,
  `route_name`, `commands.start.run`, `[commands.*]`, `[worktrees]`).
- It **replaces** that directory's `.vroom.toml` (no field merge) and creates the
  project when no `.vroom.toml` exists. `~` expands; relative paths resolve
  against the CWD.
- Validation is the manifest's: `name` and `commands.start.run` required, unknown
  keys rejected. A missing/non-directory entry is skipped and reported.
- `vroom list` carries those skips as `notices` (top-level array, omitted when
  empty); a config-declared project appears like any other row
  (`configured: true`, `declared_port`).

## Tree Groups

`primary_group` and `secondary_group` render collapsible categories in the TUI.
Projects without `primary_group` (including unconfigured directories) gather
under the default primary group `Uncategorized`; `secondary_group` without an
explicit `primary_group` is ignored. A category with only one member hides its
header (except `Uncategorized`); the project appears directly under its parent.

## Stack Rule

Run `vroom launch --list` before an unfamiliar stack. Stages run in order and services inside a stage run concurrently. Use `--dry` to inspect a stack before starting it. The TUI loads one `.vroom-compose.toml` per project group; `vroom launch` reads the compose file in the working directory.

