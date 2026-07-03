---
name: wails-v3-docs
description: Authoritative reference, mental model, and annotated URL map for building desktop (and mobile) apps with Wails v3 — the Go + web-frontend framework. Use this skill WHENEVER the user asks about Wails v3, the `wails3` CLI, or building a Wails app: installing/setup, creating a project, services & bindings between Go and the frontend, windows, menus, events, dialogs, lifecycle, building/packaging/signing for Windows/macOS/Linux, cross-platform or mobile builds, or migrating from Wails v2 or Electron. Trigger this even when the user only mentions "wails", `wails3 init`, `wails3 dev`, `wails3 build`, `wails3 generate bindings`, `application.New`, `NewService`, `app.Event.On`, or a Wails Taskfile — do NOT answer from memory, because Wails v3 is a pre-release full rewrite whose API differs substantially from v2. Read the mental model + quick reference first, then fetch the exact annotated doc URL for details.
---

# Wails v3 Documentation

Wails v3 builds cross-platform **desktop apps** (and, experimentally, **mobile apps**) from a **Go backend** + a **web frontend** (plain HTML/CSS/JS or React/Vue/Svelte). It is a **complete rewrite** of v2 and is **pre-release / ALPHA** (the API is "reasonably stable, running in production", but flags and signatures still shift). Never assume v2 knowledge transfers.

Docs base URL: `https://v3.wails.io/` (an `v3alpha.wails.io` mirror also exists; prefer `v3.wails.io`).

## How to use this skill

1. **Read the "Core mental model" below first** — it explains *why* the pieces exist, so you can reason about the API instead of pattern-matching v2 habits.
2. **Answer routine questions from the quick reference.** Install, CLI, project layout, and the services/bindings basics are captured here — no fetch needed.
3. **For anything deeper, fetch the exact annotated URL** from the map. Each entry says what that page is *for*, so pick the owner of the topic and `web_fetch` it — don't guess and don't web-search (generic search returns Wails **v2** results, which are wrong).
4. The docs site is JS-rendered, so a raw `web_fetch` sometimes returns thin content; if so, `web_search` for the page title scoped to `v3.wails.io` and fetch the result, or read the GitHub source under `github.com/wailsapp/wails`.
5. **Cite the doc URL** you used.

## Core mental model (the "theory")

Understanding these five ideas makes almost every v3 API predictable:

1. **App → Window → Run are separate phases.** v2 crammed setup, window creation, and execution into one `wails.Run()`. v3 splits them: you `application.New(options)`, then create one or more windows, then `app.Run()`. This is *why* v3 can have **multiple windows**, recreate them at runtime, and handle errors per phase — the single-window assumptions of v2 are gone.
2. **Services are your backend API.** A service is a plain Go struct; its **exported methods** become callable from the frontend. You register instances in `application.Options.Services` via `application.NewService(&T{})`. Think "controllers." Services can hold state, and can implement **lifecycle hooks** (`ServiceStartup(ctx, options)`, `ServiceShutdown()`) — that's the idiomatic place for startup/cleanup work.
3. **Bindings are the generated client library.** A static analyzer scans your services and emits a **type-safe TS/JS SDK** into `frontend/bindings/`, organized by service name (import path is just `./bindings`, no v2-style `../wailsjs/go`). It preserves comments and parameter names. Every frontend call is **async (Promise-based)**. Regenerated on every `wails3 dev`/`build` (or `wails3 generate bindings`) — **never hand-edit**.
4. **Runtime is object-oriented, not context-threaded.** v2 passed a `context.Context` into global `runtime.*` functions. v3 removes that: you call methods **directly on the application and window objects** they affect (e.g. window operations on the window). Simpler, testable, no context plumbing.
5. **Events are typed objects with optional cancellation.** No variadic `interface{}`, no manual type assertions. Register handlers with `app.Event.On...`; **hooks** (unlike plain `On`) run synchronously and can **cancel** an event — the canonical use is a "confirm before close" dialog. Cross-platform ("common") events plus OS-specific ones (e.g. `events.Mac.ApplicationDidFinishLaunching`) are available.

Two more facts that shape everything: the Go↔JS **IPC is in-memory** (no network ports), and a build produces a **single native executable with the frontend embedded** — no bundled browser. The tagline is literally "One codebase. Three platforms. No browsers," and the *same* Go/services/frontend compiles to iOS and Android unchanged.

## Quick reference

### Requirements & install
- **Go 1.25+** (`go version`).
- Install CLI: `go install github.com/wailsapp/wails/v3/cmd/wails3@latest` → `wails3` lands in `~/go/bin` (`%USERPROFILE%\go\bin`); ensure it's on `PATH`.
- Diagnose env: `wails3 doctor`. Guided setup (experimental, best on Linux): `wails3 setup`.
- Platform deps: **Windows** → WebView2 (usually preinstalled). **macOS** → Xcode CLT (`xcode-select --install`); WebKit built in. **Linux** → GTK4 + WebKitGTK 6.0 dev libs (Ubuntu 24.04+/Debian 13+: `sudo apt install build-essential pkg-config libgtk-4-dev libwebkitgtk-6.0-dev`). Older distros → legacy GTK3 via `wails3 build -tags gtk3` (removed in v3.1).
- `npm`/Node optional but expected by most templates (`pnpm`/`yarn`/`bun` work — adjust `Taskfile.yml`).

### Core CLI commands
- `wails3 init -n myapp` — new project (default: Vanilla + Vite). `-t react|vue|svelte` picks a framework; `wails3 init -l` lists templates.
- `wails3 dev` — dev mode with hot reload: **Go changes auto rebuild+restart; frontend hot-reloads**. First run is slow (deps + first binding cache).
- `wails3 build` — production build; native executable under the project's build output (the greeter walkthrough runs `./build/bin/myapp`).
- `wails3 generate bindings` — (re)generate the frontend SDK manually.
- `wails3 doctor` — environment diagnosis. Full CLI: `https://v3.wails.io/reference/cli`.

### Default project structure
```
myapp/
├── main.go              # application.New(...) → create window → app.Run()
├── greetservice.go      # example Service (struct + exported methods)
├── frontend/
│   ├── index.html
│   ├── src/main.js
│   ├── bindings/        # AUTO-GENERATED Go↔JS SDK — never edit
│   ├── package.json
│   └── vite.config.js
├── build/               # build assets/config; output binary lives here
└── Taskfile.yml         # Task/Taskfile build tasks
```

## Annotated URL map (fetch the owner of your topic)

Prefix bare paths with `https://v3.wails.io`.

### Quick Start
- `/quick-start/installation` — install CLI + per-OS prerequisites; start here for setup problems.
- `/quick-start/first-app` — 10-min greeter walkthrough; the canonical end-to-end example (services, bindings, dev loop, packaging per OS).
- `/quick-start/next-steps` — where to go after the greeter.
- `/quick-start/why-wails` — pitch/positioning vs Electron; use for "why choose Wails" questions.

### Core Concepts (read these for "how/why", not API signatures)
- `/concepts/architecture` — how Wails wires Go + webview into one binary, memory model, and where startup work belongs (services/events, *not* an `OnStartup` field).
- `/concepts/lifecycle` — the 4 phases (creation → run → event loop → shutdown) and how services/hooks manage them.
- `/concepts/bridge` — the Go↔frontend bridge (in-memory IPC) that bindings/events ride on.
- `/concepts/build-system` — how v3 compiles and packages; icon/manifest generation now exposed as CLI tool commands.
- `/concepts/manager-api` — internal manager API surface.

### Features (task-oriented API usage)
- **Windows** — create/configure/control windows: basics `/features/windows/basics`, options `/features/windows/options`, multiple windows `/features/windows/multiple`, frameless `/features/windows/frameless`, per-window events `/features/windows/events`, permissions `/features/windows/permissions`.
- **Menus** — native menus: app menu bar `/features/menus/application`, right-click `/features/menus/context`, tray icon `/features/menus/systray`, API `/features/menus/reference`.
- **Bindings & Services** — the Go↔JS contract: exposing methods `/features/bindings/methods`, defining/registering services `/features/bindings/services`, passing structs `/features/bindings/models`, enums `/features/bindings/enums`, error marshaling & tuning `/features/bindings/advanced`, do's/don'ts `/features/bindings/best-practices`.
- **Events** — pub/sub between Go and JS: system `/features/events/system`, application `/features/events/application`, per-window `/features/events/window`, your own `/features/events/custom`.
- **Dialogs** — native pickers/alerts: open/save file `/features/dialogs/file`, alert/confirm `/features/dialogs/message`, custom `/features/dialogs/custom`.
- **Other capabilities** — autostart `/features/autostart/basics/`, clipboard `/features/clipboard/basics/`, open-in-browser `/features/browser/integration/`, file drag&drop `/features/drag-and-drop/files/` + HTML `/features/drag-and-drop/html/`, local shortcuts `/features/keyboard/shortcuts/` + global `/features/keyboard/global-shortcuts/`, native notifications `/features/notifications/overview/`, screen/monitor info `/features/screens/info/`, env info `/features/environment/info/`, dock/taskbar `/features/platform/dock/`.

### Mobile (experimental — same Go code targets iOS/Android)
- `/guides/mobile` — overview & caveats · `/guides/mobile/first-mobile-app` — first run · `/guides/mobile/ios` · `/guides/mobile/android` · `/guides/mobile/mobile-api` — platform-specific bits (haptics, safe areas).

### Guides (project-level workflows)
- **Development** — project structure `/guides/dev/project-structure`, daily loop `/guides/dev/workflow`, non-default frameworks `/guides/dev/frontend-frameworks`, debugging `/guides/dev/debugging`, testing `/guides/dev/testing`.
- **Build & Package** — building `/guides/build/building`, customizing output `/guides/build/customization`, cross-compiling `/guides/build/cross-platform`, code signing `/guides/build/signing`, Windows `/guides/build/windows`, macOS `/guides/build/macos`, Linux `/guides/build/linux`, MSIX `/guides/build/msix`, obfuscation `/guides/build/obfuscation`.
- **Distribution** — in-app updater `/guides/updater`, file associations `/guides/distribution/file-associations`, custom URL protocols `/guides/distribution/custom-protocols`, single-instance lock `/guides/distribution/single-instance`.
- **Integration patterns** — frontend routing `/guides/routing`, Gin as router `/guides/patterns/gin-routing` + services `/guides/patterns/gin-services`, DB access `/guides/patterns/database`, embedding a REST API `/guides/patterns/rest-api`.
- **Advanced** — headless/server build `/guides/server-build`, custom project templates `/guides/advanced/custom-templates`, WML declarative markup `/guides/advanced/wml`, panic handling `/guides/advanced/panic-handling`, hardening `/guides/advanced/security`.

### API Reference (exact signatures)
`/reference/overview` · `/reference/application` · `/reference/window` · `/reference/menu` · `/reference/events` · `/reference/dialogs` · `/reference/frontend-runtime` (JS runtime) · `/reference/cli`.

### Migration
- `/migration/v2-to-v3` — the delta map: split `wails.Run()`, bindings reorg, typed events, context-free runtime, multi-window, service startup hooks. Read this before porting any v2 app.
- `/migration/from-electron` — Electron → Wails conceptual mapping.

### Meta
- `/whats-new` · `/status` · `/changelog` · source & issues `https://github.com/wailsapp/wails` · Discord `https://discord.gg/JDdSxwjhGf`.

## Gotchas
- **v3 ≠ v2.** Snippets using `wails` (not `wails3`), `wails.Run()`, `wailsjs/go/...` imports, or `runtime.*` calls taking a `ctx` are **v2** — translate via the migration page, don't copy them.
- **No `OnStartup` field.** Startup work goes in a service's `ServiceStartup`, an `app.Event.OnApplicationEvent(events.Common.ApplicationStarted, ...)` hook, or plain code before `app.Run()`.
- **Generated bindings are disposable** — overwritten every build; change the Go service and regenerate, never patch `frontend/bindings/`.
- **Pre-release drift** — for exact flags/signatures, fetch the live page (each shows a "Last updated" date) rather than trusting memory.
- **Linux GTK version** — default GTK4/WebKitGTK 6.0; older distros need the `-tags gtk3` legacy path (gone in v3.1).