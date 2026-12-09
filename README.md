# Tour of Privateer

An interactive, *Tour of Go*-style learning platform for **[Privateer (`pvtr`)](https://github.com/privateerproj/pvtr)** and **[`privateer-sdk`](https://github.com/privateerproj/privateer-sdk)**.

Built as a proof-of-concept for the **OpenSSF LFX Mentorship (*Privateer Tutorial Platform*)**, Tour of Privateer compiles into a single zero-dependency Go binary with an embedded responsive web UI. It guides newcomers step-by-step from inspecting their local `pvtr` installation and validating `config.yml` files to writing and running real Go SDK evaluation steps via `go test`.

---

## Key Features

- **Single-Binary, Zero External Dependencies:** Pure Go 1.25 standard library server (`embed.FS` for static web assets, no Node build step or external database required).
- **Interactive Split-Pane Workspace:**
  - Resizable lesson & code sandbox panes (mouse drag + keyboard accessible) with a responsive mobile drawer and Guide/Sandbox switcher.
  - Line-numbered code editor with `Tab`/`Shift+Tab` indentation, `Ctrl+Enter`/`⌘+Enter` run shortcut, cursor position, and live payload size tracking.
  - Persistent **Light & Dark themes**, saved code drafts, completion checkmarks, progress bar, and `#lesson-id` URL deep-linking via `localStorage`.
  - One-click **Quick Command** chips for CLI lessons and **Copy** buttons on code snippets and terminal output.
- **Multi-Mode Sandboxed Lesson Runner:**
  - **CLI Mode (`env`):** Strictly allowlisted read-only `pvtr` subcommands (`env`, `version`, `version --verbose`, `list`, `list --installed`, `list --installable`) with live binary detection (`PVTR_BIN` / `PATH`) and automatic simulated fallback.
  - **Config Validator (`config`):** Structural per-target `config.yml` validation matching `privateer-sdk` rules (validating `targets:` vs legacy `services:`, per-target `plugin`, non-empty `policy.catalogs` & `policy.applicability`, `output` format, `loglevel`, comments, and artifact paths).
  - **Real Go Test Runner (`go_embed`, `go_step`):** Executes real `go test -v -count=1` inside an isolated temporary module with `GOPROXY=off`, timeouts, and bounded concurrency.
- **Hardened HTTP Server:** Security headers (`CSP`, `X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`), strict JSON decoding with payload size limits (`413`), request timeouts, and graceful `SIGINT`/`SIGTERM` shutdown.

---

## Architecture

```mermaid
flowchart LR
    UI["Embedded Split-Pane UI (web/)"] -->|"GET /api/lessons, /api/status"| API["Go HTTP Server (main.go)"]
    UI -->|"POST /api/run"| Runner["Sandboxed Lesson Runner (runner.go)"]
    Runner -->|"env mode (allowlisted)"| PVTR["pvtr CLI (live or simulated)"]
    Runner -->|"config mode"| Cfg["Per-Target config.yml Validator"]
    Runner -->|"go_embed / go_step"| GoTest["Temp Workspace + go test -v (offline)"]
```

---

## Curriculum (2 Tracks, 5 Interactive Modules)

| # | Track | Module | Runner Mode | What You Learn & Practice |
| :-: | --- | --- | --- | --- |
| 1 | Part 1: CLI | **Architecture & Environment Check** | `env` | `pvtr` host CLI vs gRPC plugins, Gemara catalogs, `pvtr env` & `pvtr version` |
| 2 | Part 1: CLI | **Installing & Verifying Plugins** | `env` | `grc.store` coordinates, Sigstore keyless verification, TOFU pinning, `pvtr list` |
| 3 | Part 1: CLI | **Writing `config.yml` & Running Evaluations** | `config` | `targets:` vs legacy `services:`, `policy`, exit codes, live structural config validation |
| 4 | Part 2: SDK | **Scaffolding a Plugin with `generate-plugin`** | `go_embed` | `EvaluationOrchestrator`, `embed.FS` forward-slash rule (hands-on `go test` fix) |
| 5 | Part 2: SDK | **Implementing & Testing an Evaluation Step** | `go_step` | `DataLoader`, `TypedStep` semantics, unit testing 4 cases with `go test -v` |

---

## Quick Start

### Prerequisites
- **Go 1.25+** on `PATH` (required to run the server and execute Modules 4–5).
- *(Optional)* **[`pvtr`](https://github.com/privateerproj/pvtr)** on `PATH` or via `PVTR_BIN` to run live read-only CLI commands in Modules 1–2. Without `pvtr`, those modules automatically fall back to realistic simulated output.

### Run Locally

```bash
# Clone the repository
git clone https://github.com/AftAb-25/tour-of-privateer.git
cd tour-of-privateer

# Start the interactive tour server (default: http://localhost:8080)
go run .
```

Open **http://localhost:8080** in your browser.

#### Custom Port or Live `pvtr` Binary

```bash
# Listen on a custom address/port
go run . -addr 127.0.0.1:9090

# Point to a specific pvtr executable (Linux/macOS)
PVTR_BIN=/path/to/pvtr go run .

# PowerShell (Windows)
$env:PVTR_BIN="C:\path\to\pvtr.exe"; go run .
```

#### Build a Standalone Binary

```bash
go build -o tour-of-privateer .
./tour-of-privateer
```

---

## Running Tests

The test suite exercises HTTP routing, security headers, API error handling (`400`/`404`/`413`), allowlist & command-injection defenses, per-target YAML validation, and live `go test` execution for Modules 4–5:

```bash
go vet ./...
go test -v ./...
```

---

## HTTP API Reference

| Method | Endpoint | Description |
| --- | --- | --- |
| `GET` | `/` | Serves the embedded split-pane web application (`web/`) |
| `GET` | `/api/health` | Lightweight health check (`{"status":"ok"}`) |
| `GET` | `/api/status` | Reports `pvtrMode` (`live` \| `simulated`), `goAvailable`, and `lessonCount` |
| `GET` | `/api/lessons` | Returns the ordered curriculum metadata, HTML content, starter code, hints, and quick commands |
| `POST` | `/api/run` | Executes a lesson submission (`{"lessonId": "...", "code": "..."}`) and returns `{"passed", "output", "modeUsed", "durationMs"}` |

---

## Project Structure

```text
tour-of-privateer/
├── main.go          # HTTP router, security headers, JSON validation, graceful shutdown
├── lessons.go       # Curriculum definitions (5 modules across CLI & SDK tracks)
├── runner.go        # Allowlisted pvtr runner, YAML config validator, isolated go test runner
├── main_test.go     # Unit & HTTP integration tests
├── web/
│   ├── index.html   # Accessible split-pane UI markup
│   ├── styles.css   # Dark/light theme tokens, responsive drawer & splitter styles
│   └── app.js       # Editor UX, draft/progress persistence, API client, toasts
└── go.mod           # Zero-dependency Go 1.25 module
```

---

## Security Note

Modules 4 and 5 execute real `go test` processes locally in temporary directories (`GOPROXY=off`, 15 s timeout, bounded concurrency). This is designed for **local single-user learning** (similar to the local `tour` binary for Go) and is not intended to be exposed to untrusted public internet traffic without container/VM sandboxing.

---

## Companion Sample Plugin

See **[`pvtr-sample-plugin`](https://github.com/AftAb-25/pvtr-sample-plugin)** for a complete, runnable plugin scaffolded with `pvtr generate-plugin` implementing `OSPS-VM-01.01` and `OSPS-VM-02.01` with unit tests and `pvtr benchmark` verification.
