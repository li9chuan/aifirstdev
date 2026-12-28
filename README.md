# aiFirstDev

English | [简体中文](./README.zh-CN.md)

**v0.8.0 adds independent credential verification, optional accounts with revocable sessions, and Proxy authentication expiry/revalidation. Account APIs and storage are breaking changes; read the [migration notes](docs/releases/v0.8.0.md).**

[v0.9.1](docs/releases/v0.9.1.md) adds optional HTTP-01 validation for automatic certificate issuance and renewal. The HTTPS listener can use a separate port. TLS-ALPN-01 remains the default.

[v0.9.0](docs/releases/v0.9.0.md) requires Go 1.27.5 and supports Luban 5.2.0 only. Review the [migration guide](docs/luban-5-design.md) before regenerating tables.

[v0.8.3](docs/releases/v0.8.3.md) fixes a Vite development server vulnerability in Proxy Web and the desktool example.

See [v0.8.2](docs/releases/v0.8.2.md) for optional inbox retention based on new deliveries and [v0.8.1](docs/releases/v0.8.1.md) for identity lookup and offline import cleanup.

The [v0.7.1 patch](docs/releases/v0.7.1.md) closes WebSockets whose upgrade overlaps shutdown, without changing public APIs or protocols.

Read the [v0.7.0 release notes](docs/releases/v0.7.0.md) before upgrading logging imports, handlers, Stat calls, or log consumers. Native HTTPS/WSS setup and limits are covered in [v0.6.0](docs/releases/v0.6.0.md), and earlier Mail migrations in [v0.5.0](docs/releases/v0.5.0.md).
Documentation follows its source snapshot. Applications should use the documentation and rules for their pinned version.

This release requires Go 1.27.5 or newer. Frontend development uses Node.js 24.22.1 LTS or a newer 24.x release.
The canonical repository is [li9chuan/aifirstdev](https://github.com/li9chuan/aifirstdev).
The desktop example currently targets Windows amd64 and Wails 3 beta.34.

aiFirstDev is a lightweight backend framework for AI-first development. It is
organized as one framework Go module with two separate example modules in the local workspace. The current runtime first
covers game backend scenarios, while the framework language uses user/service
runtime concepts. Business applications name their own backend services by
domain, making the framework extensible to Wails tools, desktop applications,
and other business backends.

Directories retain their responsibility, API, and dependency boundaries while
sharing one framework version. Business projects continue to write feature code:

- [aifd-contracts](aifd-contracts/README.md): minimal shared contracts.
- [aifd-auth](aifd-auth/README.md): signed tickets shared by the account center and proxy.
- [aifd-account](aifd-account/README.md): login identity, global account IDs, provider binding, and
  login payload/token issuance. Business user, owner, and realm mappings belong
  to the application.
- [aifd-client](aifd-client/README.md): Go client connections, login, message routing, and requests.
- [aifd-config](aifd-config/README.md): typed configuration bundle lifecycle, validation, manifest diff,
  and Luban bundle builder adapters.
- [aifd-llm](aifd-llm/README.md): provider-neutral LLM request, response, stream, error, and adapter
  contracts.
- [aifd-log](aifd-log/README.md): local text logs, typed CSV Stat, and size/calendar-day rotation.
- [aifd-observe](aifd-observe/README.md): observable events, optional logging adapters, async sinks, and bounded queries.
- [aifd-proxy](aifd-proxy/README.md): client gateway contracts, sessions, delivery, and adapters.
- [aifd-robot](aifd-robot/README.md): integration test robots, run groups, behaviors, and statistics.
- [aifd-rpc](aifd-rpc/README.md): RPC contracts, routing, dispatchers, and adapters.
- [aifd-rdb](aifd-rdb/README.md): persistence saver primitives and storage adapters.
- [aifd-runtime](aifd-runtime/README.md): user/service runtime, user store, module lifecycle, and
  configuration/lifecycle helpers.
- [aifd-schema](aifd-schema/README.md): proto/message descriptions, compatibility checks, and RPC
  binding.
- [aifd-tools](aifd-tools/README.md): CLI, tool installation, and a reserved update command.
- [aifd-rules](aifd-rules/README.md): AI rules, skills, templates, and checklists.
- [aifd-plugins/mail](aifd-plugins/mail/README.md): optional mail storage, mailbox access, and runtime modules,
  explicitly composed by the application.
- [aifd-examples](aifd-examples/README.md): business-shape examples. `minigame` demonstrates the full
  game backend framework flow, and `desktool` demonstrates a desktop tool.

Dependencies must remain one-way:

```text
business projects
  -> aifd-runtime
       -> auth/account/client/config/observe/proxy/robot/rpc/rdb/schema
       -> aifd-log
  -> aifd-llm

infrastructure -> aifd-contracts / aifd-log (as needed)
aifd-log -> standard library + Lumberjack
```

`aifd-config`, `aifd-llm`, `aifd-log`, `aifd-observe`, `aifd-proxy`, `aifd-robot`,
`aifd-rpc`, `aifd-rdb`, and `aifd-schema` do not understand player, world,
feature, DBPlayer, concrete `.proto` files, real Luban tables, or business
prompt policy. `aifd-runtime` provides `service.Service` and `user.Runtime`;
game, player, world, and similar terms belong only to business examples, not to
the framework public API.

The framework is still in a new-design stage. Framework APIs are intentionally
allowed to converge through breaking changes toward the smallest business-facing
surface. Experimental legacy interfaces do not keep compatibility wrappers.
Complexity should move down into the framework layer, while business projects
only touch the necessary business parameters and domain objects.

Module taxonomy and future `aifd-core` admission rules are described in
[docs/module-boundary.md](docs/module-boundary.md). Scope runtime organization
principles are described in [docs/scope-runtime.md](docs/scope-runtime.md).

## Documentation

- [Task-oriented documentation and source map](docs/README.md): find usage, design, code, and verification entrypoints. Start a business application with the [integration guide](docs/application-integration.md).
- AI development and review: start with [agent rules](AGENTS.md). The [rules guide](aifd-rules/README.md) explains document ownership, and the [skills index](aifd-rules/skills/README.md) routes tasks to workflows.
- Code review: use the [project and feature review skill](aifd-rules/skills/runtime-feature-review/SKILL.md), which selects relevant items from the [review checklist](aifd-rules/checklists/review.md).
- Design references: [module boundaries](docs/module-boundary.md), [runtime organization](docs/scope-runtime.md), and [update policy](docs/update-policy.md). Module links above lead to usage and related workflows; see the [examples guide](aifd-examples/README.md) for application wiring.
- Public HTTPS/WSS: [native HTTP server](aifd-proxy/adapters/httpserver/README.md), [design and limitations](docs/native-https-design.md), and a [runnable example](aifd-examples/native-https/README.md). Manual certificates and automatic ACME management are optional; CA rate-limit handling is still incomplete.

The linked design documents and skills are currently written in Chinese.

## Quick start

AI-first describes the development workflow: repository rules, skills, templates,
and reproducible checks help AI agents work within module boundaries. Applications
do not require an LLM at runtime; `aifd-llm` is optional.

Install Go 1.27.5 or later and Git, then start the in-memory backend example:

```powershell
git clone https://github.com/li9chuan/aifirstdev.git
cd aifirstdev/aifd-examples/minigame
go run ./cmd/minigame
```

In a second terminal, from the same `aifd-examples/minigame` directory:

```powershell
go run ./cmd/client -uid 1001 -counter-delta 1
```

On a fresh server the client prints `auth ret=0` and counter `value=1`.
This default example uses local RPC and memory storage; no Redis or NATS service
is required. Stop the server with Ctrl+C. See [minigame](aifd-examples/minigame/README.md)
for split services and [desktool](aifd-examples/desktool/README.md) for the desktop example.
Desktop builds additionally need Node.js/npm and the pinned Wails CLI; Windows
installer builds need NSIS.

## Use from another Go project

From an initialized Go module outside this workspace, pin the whole framework.
Use the unified framework version and its current package APIs:

```powershell
go get github.com/li9chuan/aifirstdev@v0.9.1
go install github.com/li9chuan/aifirstdev/aifd-tools/cmd/aifd@v0.9.1
```

Framework packages, CLI, and official plugins share the root `go.mod/go.sum` and
one root release tag. The two example modules isolate their build environments
and verify consumption; they do not receive separate release tags.
See the [version and release policy](docs/update-policy.md).

`aifd update` is a reserved placeholder: it prints guidance but does not check,
download, or apply updates. Third-party tool versions remain pinned in `aifd.lock`.

## Build and verify

Use Go 1.27.5 or later, Node.js 24.22.1 or a newer 24.x release with npm, and PowerShell 5.1 or 7.
Put `go`, `node`, and `npm` on PATH, then run from the repository root:

```powershell
.\scripts\verify.ps1
```

If Windows PowerShell 5.1 blocks local scripts, run
`powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\verify.ps1`.
This sets the execution policy for that process only.

The script installs the locked frontend dependencies with `npm ci`, tests and
builds both the desktool frontend and proxy Web client, then runs
`go test -mod=readonly -count=1 -timeout=2m ./...` in the root module and both
examples listed in `go.work`, with workspace mode disabled to test each declared
dependency graph. Root-level `go test ./...` covers framework packages but excludes
the two nested examples.
The first run needs network access to download dependencies.

Desktool embeds `frontend/dist` in Go; build its frontend before running its Go
tests. Frontend output and installer downloads are generated locally and are not
versioned. Protobuf sources, generated bindings, and dependency lockfiles remain
in the repository.

The two external NATS integration tests are skipped when `AIFD_NATS_URL` is unset.
Set it to a reachable test NATS server to include them; the verification script
does not start an external server. Native desktop execution and Windows installer
builds are separate checks; see [desktool](aifd-examples/desktool/README.md).
ACME/Pebble integration tests additionally require the `integration` build tag and
`AIFD_PEBBLE_BIN`; the default script does not run them. See [HTTPS verification](aifd-proxy/adapters/httpserver/README.md#验证).
Mail's real Redis tests use `AIFD_REDIS_SERVER` or a `redis-server` executable on PATH,
and otherwise skip by default. Set `AIFD_MAIL_REDIS_REQUIRED=1` to make a missing dependency fail;
see [Mail verification](aifd-plugins/mail/README.md#验证).

## License

Copyright 2026 aiFirstDev contributors. Licensed under [Apache-2.0](LICENSE).
Third-party components retain their own licenses; the desktop packaging assets
and templates have [third-party notices](aifd-examples/desktool/THIRD_PARTY_NOTICES).
