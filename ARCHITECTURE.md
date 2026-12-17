# One CLI architecture / 架构边界

This file records source boundaries for maintainers and agents. Discover commands from the current executable (`one help --all`) and tasks from workspace configuration (`one run --list -o json`).

此文件仅记录维护者和 AI 所需的代码边界。命令与任务以当前可执行文件和工作区配置为准。

| Path / 路径 | Ownership / 职责 |
| --- | --- |
| `packages/cli` | `one` executable, Cobra commands, terminal input/output / CLI 入口、命令和终端交互 |
| `packages/one-core` | Shared use cases, domain models, integrations and embedded templates/skills / 共享业务、集成、内置模板与技能 |
| `services/dashboard` | Loopback HTTP service and embedded browser assets / 本机 HTTP 服务与嵌入的网页资源 |
| `apps/dashboard` | React workspace Dashboard / 工作区浏览器界面 |
| `apps/website` | Next.js static homepage; exports to `out/` / Next.js 静态官网 |
| `packages/templates` | Module template sources, including `nextjs-site` and `fumadocs-docs` / 模块模板源 |
| `packages/agent-skills` | Agent guidance embedded in CLI builds / CLI 构建时内置的 AI 指引 |

`go.work` contains three modules: CLI, One Core and Dashboard. Go modules inside templates remain independent fixtures.

`go.work` 仅登记 CLI、One Core 和 Dashboard 三个模块；模板中的 Go 模块独立管理。

## Go boundaries / Go 分层

- `one-core/pkg/bootstrap` composes private adapters and exposes dependencies to transports. Transports parse input and render results; reusable workflows belong to application services or feature modules.
- `one-core/pkg/application` owns use cases and execution state. `execution.Scope` holds a standard `context.Context`; `Derive` copies scope fields while retaining cancellation, deadlines and values. Resource owners manage their own cleanup.
- `one-core/pkg/core` owns domain models, `pkg/ports` defines integration contracts, and `internal/adapters` implements runtime and storage adapters. Built-in vendor integrations live under `pkg/plugins`.
- `pkg/platform` provides shared transport-neutral technical capabilities; CLI-only terminal UI, prompts, structured output, Cobra i18n, and self-update live under `packages/cli/internal`. `internal/resources/bundled` embeds generated templates, registry and skills; regenerate through `one mise run sync-bundled`.

入口通过 bootstrap 组装依赖。可复用业务放在 application / modules，接口契约放在 ports，运行时与存储适配器放在 internal/adapters，厂商集成放在 pkg/plugins。执行上下文使用标准库 context；资源由实际创建者负责清理。

## CLI lifecycle and plugins / CLI 生命周期与插件

The process handles version probes first, initializes One storage, and handles private update workers before constructing the application. `cli.NewApplication` composes shared capabilities and registers plugin commands without opening credentials or making remote requests. Each invocation then resolves output mode and locale, refreshes command translations, and handles help and workspace summaries locally.

进程先处理版本探测，再初始化 One 存储、处理私有更新进程。`cli.NewApplication` 装配共享能力、注册插件命令，构造期间不读取凭据、不发远端请求。每次执行先解析输出格式和语言、刷新命令翻译，再处理帮助和工作区摘要。

For command execution, `packages/cli/internal/lifecycle` runs `Start` for all plugins, then `BeforeCommand`, the command, `AfterCommand`, and cleanup. Start/before run in registration order; after/cleanup unwind in reverse order, including command errors, partial startup failure, and cancellation. Cleanup receives a bounded context independent of invocation cancellation. Help and local summaries do not start plugin resources. The caller owns signal handling and the final error/exit-code envelope.

命令执行顺序为 `Start → BeforeCommand → 命令 → AfterCommand → 清理`。启动与执行前钩子按注册顺序运行，执行后钩子与清理逆序运行；部分启动失败、命令错误和取消均会收尾。清理使用独立且有超时的上下文。帮助和本地摘要不启动插件资源，信号与最终错误、退出码由 CLI 统一处理。

`one-core/pkg/plugins.Plugin` contributes `environment.Backend` implementations, secret loaders, and an optional shared-credential loader. `cli/internal/lifecycle.Plugin` registers commands, and plugins can implement optional lifecycle hooks. Each application owns its registries. Composition rejects duplicate plugin identities, backend registrations, global loaders, and command names or aliases. `NewApplication()` constructs the core CLI with an empty plugin set. The default CLI and Dashboard install Infisical.

`one-core/pkg/plugins.Plugin` 提供 `environment.Backend` 实现、变量加载器和可选的共享凭据加载器。`cli/internal/lifecycle.Plugin` 负责注册命令，插件也可以实现生命周期钩子。每个应用实例拥有自己的注册表。插件标识、后端、全局加载器、命令名或别名重复时，装配会失败。`NewApplication()` 使用空插件列表构造核心 CLI，默认的 CLI 与 Dashboard 都装配 Infisical。

Infisical owns its pure `net/http` remote client, session storage, workspace binding (including its `credential_bindings` table in `one.db`), shared credentials, CLI `login`/`logout`/`whoami`/`env` commands, and Dashboard `/session` + `/shared-credentials` routes (mounted via `dashboard.Plugin`). Shared code is in `one-core/pkg/plugins/infisical`, private vendor code in its `internal/remote`, and CLI/Dashboard adapters in `cli/internal/plugins/infisical`. `services/dashboard` itself has no direct dependency on Infisical. The generic environment service dispatches through an injected backend; task and arbitrary-command execution use injected loaders. Existing `[env.infisical]` manifest fields, protocol values, and CLI commands remain compatible. This is a compiled-in extension boundary, not dynamic Go `.so` loading or a separately installed executable.

Infisical 插件拥有基于标准库 `net/http` 的远端客户端、会话存储、工作区绑定（含 `one.db` 中的 `credential_bindings` 表）、共享凭据、账号/环境命令，以及通过 `dashboard.Plugin` 挂载的 Dashboard 路由。`services/dashboard` 本身不直接依赖 Infisical。通用环境服务通过注入的后端派发操作，任务和任意命令通过注入的加载器取变量。现有 `[env.infisical]`、协议值和 CLI 命令保持兼容。插件随程序编译，不采用 Go `.so` 动态加载或独立安装的可执行文件。

## Browser Dashboard / 浏览器 Dashboard

`one serve` starts the Go HTTP service inside the CLI process. It serves React and the authenticated API on one loopback origin. The launch URL exchanges a one-time ticket for an HTTP-only browser session. Dashboard routes use the same One Core use cases as CLI commands.

`one serve` 在 CLI 进程内启动本机 HTTP 服务，网页与 API 使用同一来源。启动链接的一次性票据换取浏览器会话。工作区、模块及凭据操作复用 CLI 的 One Core 业务逻辑。

One Core owns the `$ONE_HOME/data/one.db` SQLite schema shared by CLI and Dashboard. Project manifests and toolchain files remain owned by their repositories and tools.

One Core 维护 CLI 与网页共享的 `$ONE_HOME/data/one.db` SQLite 表结构。项目清单与工具链文件由仓库和对应工具维护。

## Source of truth / 事实来源

Use `one.manifest.toml`, `.config/mise/conf.d/one.toml`, `mise.toml`, template registry, command help and current source for details. Follow `AGENTS.md` for changes and `RELEASING.md` for releases. The website contains no documentation runtime; the CLI's Fumadocs template remains available.

细节以 manifest、任务配置、模板 registry、命令帮助和实际源码为准；修改遵循 AGENTS，发布遵循 RELEASING。官网不再承载文档运行时，CLI 的 Fumadocs 模板继续保留。
