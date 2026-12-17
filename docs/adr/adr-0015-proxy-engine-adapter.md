# ADR-0015 — Proxy engine adapter and TUI lifecycle toggle

- Status: accepted
- Date: 2026-12-17

Supersedes the "vroom never starts the proxy" constraint of ADR-0013 while keeping its route
registration and verification rules.

## Decision

1. `internal/proxy` defines the engine-agnostic contract (`Engine`, `EngineStatus`,
   `Result`, `Ownership`). Portless types are aliases so existing route logic stays
   compatible without leaking adapter types into the UI.
2. `internal/proxy/engines` is the single registry. `[proxy] engine` selects the adapter;
   unknown engines resolve to an unavailable adapter (⚠ icon), never a startup failure.
3. The portless adapter implements `Status`, `Start` and `Stop` with argv, never a shell
   string. `start_args` holds adapter-specific flags (for example
   `["proxy","start","-p","1355","--no-tls"]`).
4. The TUI shows one engine-agnostic badge in the Projects box title:
   `●` running, `○` stopped, `⚠` unavailable. `P` (keybinding action `proxy`) toggles
   start/stop. `[proxy] autostart` defaults to false.
5. The proxy remains global infrastructure; project composers never own or start it.
