# Tour of Privateer (Proof of Concept)

An interactive, *Tour of Go*-style learning platform prototype for **[Privateer (`pvtr`)](https://github.com/privateerproj/pvtr)** and **[`privateer-sdk`](https://github.com/privateerproj/privateer-sdk)**.

Built as a lightweight proof-of-concept for the OpenSSF LFX Mentorship (*Privateer Tutorial Platform*): a single-binary Go web app with an embedded split-pane UI that walks newcomers from their first `pvtr` evaluation run to writing and testing custom Go SDK steps.

## Architecture

```mermaid
flowchart LR
    UI["Embedded Split-Pane UI (web/)"] -->|"GET /api/lessons"| API["Go HTTP Server (main.go)"]
    UI -->|"POST /api/run"| Runner["Sandboxed Lesson Runner (runner.go)"]
    Runner -->|"env mode (allowlisted)"| PVTR["pvtr CLI (or simulated fallback)"]
    Runner -->|"config mode"| Cfg["config.yml Structural Validator"]
    Runner -->|"go_embed / go_step"| GoTest["Temp Workspace + go test -v"]
```

## Curriculum (2 Tracks, 5 Interactive Modules)

| # | Track | Module | What It Teaches & Exercises |
| --- | --- | --- | --- |
| 1 | Part 1: CLI | **Architecture & Environment Check** | `pvtr` + gRPC plugins + Gemara + `pvtr env` |
| 2 | Part 1: CLI | **Installing & Verifying Plugins** | `grc.store`, Sigstore keyless verification, TOFU pinning, `pvtr install --local` |
| 3 | Part 1: CLI | **Writing `config.yml` & Running Evaluations** | `targets:` vs legacy `services:`, `policy`, exit codes, interactive config validator |
| 4 | Part 2: SDK | **Scaffolding a Plugin with `generate-plugin`** | `EvaluationOrchestrator`, `embed.FS` forward-slash rule (hands-on `go test` challenge) |
| 5 | Part 2: SDK | **Implementing & Testing an Evaluation Step** | `DataLoader`, `TypedStep` semantics, unit testing & `pvtr benchmark` |

## Running Locally

```bash
# Run unit tests (executes all HTTP + real `go test` runner checks)
go test -v ./...

# Start the interactive tour UI
go run .
# Open http://localhost:8080
```

To execute live read-only `pvtr` commands in Modules 1–2 (`pvtr env`, `pvtr version`, `pvtr list --installed`), ensure `pvtr` is on `PATH` or pass `PVTR_BIN`:

```bash
PVTR_BIN=/path/to/pvtr go run .
```

## Companion Sample Plugin

See [`pvtr-sample-plugin`](https://github.com/AftAb-25/pvtr-sample-plugin) for a complete, runnable plugin scaffolded with `pvtr generate-plugin` implementing `OSPS-VM-01.01` and `OSPS-VM-02.01` with unit tests and `pvtr benchmark` verification.
