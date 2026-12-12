# Catalyst
A `Clean Architecture` microservice template written in `Go`.

![catalyst_logo](./docs/img/catalyst_logo.svg)

[![CI](https://github.com/kosatnkn/catalyst/actions/workflows/ci.yml/badge.svg)](https://github.com/kosatnkn/catalyst/actions/workflows/ci.yml)
[![CodeQL](https://github.com/kosatnkn/catalyst/actions/workflows/codeql-analysis.yml/badge.svg)](https://github.com/kosatnkn/catalyst/actions/workflows/codeql-analysis.yml)
[![Coverage Status](https://coveralls.io/repos/github/kosatnkn/catalyst/badge.svg?branch=master)](https://coveralls.io/github/kosatnkn/catalyst?branch=master)
![Open Issues](https://img.shields.io/github/issues/kosatnkn/catalyst)
![GitHub release (latest by date)](https://img.shields.io/github/v/release/kosatnkn/catalyst)
[![Go Reference](https://pkg.go.dev/badge/github.com/kosatnkn/catalyst/v3.svg)](https://pkg.go.dev/github.com/kosatnkn/catalyst/v3)

## 1. Introduction
For **version 3** of **Catalyst**, my main focus was to make it simple, clean and upgradable. Looking back, these are the very things I struggled with in both previous versions. Especially upgradability.

I have removed a substantial amount of code that I had passionately written for **Catalyst** over the years. In hindsight, I realized that I was just reinventing the wheel again and again, while better alternatives already existed. The more code I added for things like dynamic IoC container resolution, generalized DB transactions, and even logging and metric generation, the more opinionated **Catalyst** became.

With all that bulk gone, **Catalyst** has become more of a template. Now, instead of dictating which resources to use, **Catalyst** simply defines where each type of resource should go. As the developer, you have the freedom to choose whatever you feel best fits your implementation.

For example, you can use a simple struct implementation as the IoC container and resolve it manually. This is what I’ve done here for demo purposes (and also what I would actually do unless there’s a very good reason to opt for something else). Alternatively, you can plug in a heavy-duty IoC container. The same applies to loggers, database adapters, and so on.

I’m maintaining a separate GitHub repository at [kosatnkn/catalyst-pkgs](https://github.com/kosatnkn/catalyst-pkgs) to host some of the packages I use here. The logger is a wrapper around [rs/zerolog](https://github.com/rs/zerolog), and the configuration parser is a wrapper around [spf13/viper](https://github.com/spf13/viper). Feel free to swap them out for whatever better suits your needs.

## 2. Architecture
There are many ways to organize a project that follows the **Clean Architecture** paradigm. This is how I’ve organized **Catalyst**.

![Clean Architecture](./docs/img/clean_arch.drawio.svg)

When this architecture is mapped to the directory structure of **Catalyst**, it looks like this.

![Clean Architecture Dir Mapping](./docs/img/clean_arch_dir_mapping.drawio.svg)

### 2.1. Domain
The **Domain** contains all the business logic executed by the microservice. It consists of three main parts: **Entities**, **Use Cases**, and **Boundary**.

#### 2.1.1. Entities
**Entities** define the data model for the domain. These are simple `Go` structs used within the domain as well as across the domain boundary to transfer data.

#### 2.1.2. Usecases
**Usecases** contain all the business logic. Any external dependencies needed by the Use Cases (e.g., database resources) are injected into them using dependency inversion.

#### 2.1.3. Boundary
The **Boundary** marks the interface between the **Domain** and the **orchestration layers**. It contains contracts (`Go` interfaces) that facilitate dependency inversion.

### 2.2. Orchestration
Orchestration contains **Infrastructure**, **Presentation** and **Persistence**.

#### 2.2.1. Infrastructure
**Infrastructure** contains the lowest-level resources needed by the microservice, such as configuration, the IoC container and the readiness updater.

#### 2.2.2. Presentation
**Presentation** contains all outward-facing interfaces. These are the communication channels between the microservice and the outside world. This is where you place your RESTful, GraphQL, gRPC, or WebSocket servers. It’s worth noting that you don’t need to implement all of these in a single microservice; it solely depends on the specifics of your implementation.

Telemetry configurations for metrics and traces can be set up here as well. However, with currently available options, I would use an [eBPF](https://ebpf.io/) collector to gather telemetry. Unless you need to export custom metrics from your service, this approach provides sufficient information about your service.

#### 2.2.3. Persistence
**Persistence** is used to hold all data-related resources, whether it’s simple file writes, an RDBMS, an object store, or even an event-sourcing system backed by a local store. The important thing to remember is that all implementation details should be encapsulated within the **Persistence** layer. The **Domain** using these resources must not know (or care) about how persistence is implemented. Saving to a static file should be no different than saving to a messaging backend from the perspective of the **Domain** layer. All complexities related to the underlying persistence technologies should remain contained within the **Persistence** layer.

## 3. Usage
### 3.1. Create New
**Catalyst** comes with a script that makes it easy to create new projects from it. You can find this script included with each release. It is version-locked to that specific release.

Use the following command to directly create a new microservice using **Catalyst** in your current working directory.
```shell
curl -fsSL https://github.com/kosatnkn/catalyst/releases/download/v3.4.1/new_from_v3.4.1.sh | bash -s -- --module="example.com/dummyuser/sampler" --yes
```

If you prefer to first download the script, inspect it, and then run it (which is the safer approach), use following commands.
```shell
# download first
curl -fsSL -o new_from_v3.4.1.sh https://github.com/kosatnkn/catalyst/releases/download/v3.4.1/new_from_v3.4.1.sh

# inspect
# ...

# once ready, run
chmod +x new_from_v3.4.1.sh
./new_from_v3.4.1.sh --module="example.com/dummyuser/sampler"
```

> **NOTE:**
>
>The directory name for your new microservice will be inferred from the Go module name that you provide with the `--module` parameter.
>
> The script can handle version information in the module name when inferring the directory name. For example, both `example.com/dummyuser/sampler` and `example.com/dummyuser/sampler/v2` will produce `sampler` as the directory name.

### 3.2. Understanding How it Works
The best place to start how a microservice based on Catalyst works is the `main.go` file and the `run` function (called by `main`).

You can easily identify how the microservice starts up and shuts down by going through the `run` function in execution order.

By default it will,
- Parse all configurations in to the `infra.Config` struct.
- Resolve the container.
- Start components in the **Presentation** layer. By default this is the `REST` server, you can additionally place components like a `WebSocket` server, a `GRPC` server or `GraphQL` server, etc. here depending on your need. If you are planning to configure custom `Telemetry` server that too can go here.
- Block the `run` function until an interrupt signal is received or a server fails. On failure, `run` returns the error after tearing everything down and the service exits with code 1.

### 3.3. Configuration
You can provide configurations in one of two ways. Using a `config.yaml` file or using environment variables.

#### 3.2.1. Configure Using `config.yaml`
You can start by using the `config.yaml.example` file to create the basic `config.yaml` file. The current setup expects the config file (if there is a one) to be named as `config.yaml`.

The structure of the `config.yaml` file depends on the structure of the `Config` struct in `./infra/config.go` file.

#### 3.2.2. Configure Using Environment Variables
> NOTE: When using environment variables it will override values read from the `config.yaml` file.

To avoid conflicts environment variables used are prefixed. The prefix to use is configurable (see `confSettings` in `main.go`).

Names of environment variables too depends on the structure of the `Config` struct in `./infra/config.go` file. You can find an example usage in the `Makefile`s `run-with-env` section.

### 3.3. Metadata
Basic set of metadata such as build info for the microservice can be obtained using the `metadata` package that comes with the microservice.

You will have to use `make build` or `make run` commands from the `Makefile` to have these metadata properly read and loaded.

If you need to add some additional static metadata, you can put them in the `./metadata.txt` file.

### 3.4. Makefile
A `Makefile` is used to streamline `run`, `build`, `test` and `dependency update` workflows.

### 3.5 Readiness Updater
The readiness updater keeps track of the state of critical components of the service and expose the readiness through a `/readyz` REST endpoint.

This can be used by readiness probes (i.e. in Kubernetes) to assess the health of the service.

The implementation is straightforward.
- The readiness updater comes from `github.com/kosatnkn/catalyst-pkgs` (`infra/readiness/basic`), behind the `Readiness` interface in `./infra/contracts.go`.
- It is loaded and configured while resolving the IoC container, you can find inline comments describing the process.
- The created readiness object can be passed to other objects so that the central readiness state can be updated from within those objects. A sample update flow is written in `./persistence/postgres/account_retriever_postgres.go` which updates the readiness of the database adapter.
- The service's own component, named after `app.name`, tracks the lifecycle of the service itself. It turns ready once every server has started, and not ready as soon as a terminate signal is received. The service then keeps serving for `app.drain` (set it to about `5s` in Kubernetes) so that the orchestrator stops routing new requests to it before it shuts down.

### 3.6 Profiler
The profiling server exposes Go's `pprof` endpoints on a dedicated internal port, separate from the main REST server. It covers CPU usage, heap snapshots, goroutine traces, and allocation profiles.

This enables both live capture via `go tool pprof` and a quick plain-text runtime stats snapshot without any tooling
by accessing `/debug/stats` endpoint i.e. (http://localhost:6060/debug/stats).

The server is lifecycle-managed identically to other servers in the service (Start/Stop) and can be disabled entirely via config with no code changes required.
It binds to `127.0.0.1` by default, so it is not reachable from outside the host or pod unless `telemetry.profiler.host` is changed.

> **NOTE:** The server only serves the following paths. The root (`/`) redirects to `/debug/pprof/`.
> - `/debug/pprof/`: index of all available profiles (http://127.0.0.1:6060/debug/pprof/)
> - `/debug/stats`: plain-text runtime stats snapshot (http://127.0.0.1:6060/debug/stats)

[More details here](./presentation/telemetry/profile/README.md)

### 3.7 AI Coding Agents
Project instructions for AI coding agents live in [`AGENTS.md`](./AGENTS.md), following the open [AGENTS.md](https://agents.md) convention. It is the single source of truth, and tool-specific files should only point to it instead of duplicating its content.

Tool-specific config is personal, so keep it out of commits. `CLAUDE.md`, `CLAUDE.local.md` and `.claude/` are already gitignored. For other tools, prefer their user-level config, or add their local files to `.gitignore`.

| Agent | Reads `AGENTS.md` natively | Setup |
|---|---|---|
| OpenAI Codex | Yes | None |
| Cursor | Yes | None |
| GitHub Copilot | Yes | None for the Copilot coding agent. In VS Code, make sure the `chat.useAgentsMdFile` setting is enabled |
| Claude Code | No (reads `CLAUDE.md`) | Create `CLAUDE.md` with an import (see below) |
| Gemini CLI | No (reads `GEMINI.md`) | Point its context file setting at `AGENTS.md` (see below) |

Other agents that follow the convention (e.g. Zed, Windsurf, Jules, Amp) should also pick up `AGENTS.md` without any setup.

#### Claude Code
Create a `CLAUDE.md` in the project root that imports `AGENTS.md`:
```shell
echo "@AGENTS.md" > CLAUDE.md
```
Add any Claude-specific instructions below the import line. Put personal notes in `CLAUDE.local.md`.

#### Gemini CLI
Add the following to `~/.gemini/settings.json` (user-level), or to `.gemini/settings.json` in the project:
```json
{
  "context": {
    "fileName": ["AGENTS.md", "GEMINI.md"]
  }
}
```

