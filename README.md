# One CLI

[![Latest Release](https://img.shields.io/github/v/release/1cli-team/one-cli?sort=semver)](https://github.com/1cli-team/one-cli/releases/latest)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Website](https://img.shields.io/badge/Website-1cli.dev-black)](https://www.1cli.dev/)
[![Discussions](https://img.shields.io/github/discussions/1cli-team/one-cli)](https://github.com/1cli-team/one-cli/discussions)

**Polyglot workspace CLI & zero-disk secret manager for the AI coding era** — create full-stack modules, run multi-language tasks in a live TUI, inject secrets without `.env` files on disk, and manage workspaces in an embedded local browser dashboard. Ships as a single ~20 MB static Go binary.

**面向 AI 编程时代的多语言工作区工具与零 `.env` 落盘密钥管理** —— 统一管理 Go / TypeScript / Python / Bun / Deno / Flutter / Swift 多语言模块，自带交互式任务 TUI、零落盘密钥注入与内嵌本机浏览器 Dashboard，单个约 20 MB 静态 Go 二进制开箱即用。

[Website / 官网](https://www.1cli.dev/) · [Releases / 下载](https://github.com/1cli-team/one-cli/releases/latest) · [Discussions / 社区讨论](https://github.com/1cli-team/one-cli/discussions) · [Agent Skills / AI 技能](packages/agent-skills/skills)

<p align="center">
  <img src="docs/assets/dashboard-env.png" alt="One CLI Dashboard — unified workspace environment variables table" width="100%" />
  <br />
  <sub><code>one serve</code> — Embedded local browser Dashboard: manage workspace &amp; module environment variables in one searchable grouped table, with zero <code>.env</code> files on disk.</sub>
</p>

<p align="center">
  <img src="docs/assets/run-tui.png" alt="One CLI interactive task runner TUI" width="100%" />
  <br />
  <sub><code>one run dev</code> — Multi-language Process Compose TUI running TypeScript, Go, and Python tasks with live log search and in-memory secret injection.</sub>
</p>

---

## Why One CLI? / 为什么用 One CLI？

- **Zero `.env` files on disk / 零 `.env` 落盘，防止 AI Agent 误读密钥**：Coding agents (Claude Code, Cursor, Codex) routinely read local `.env` files into prompts and session logs. `one run` and `one exec` inject live Infisical secrets directly into process memory along the workspace inheritance chain (`/` → `/apps/web`), plus cross-repo shared credentials.
- **Polyglot monorepos without lock-in / 原生多语言工作区，零框架锁定**：Composes standard `pnpm workspace`, `go.work`, `uv workspace`, Flutter `pub`, and `mise` — pinning managed runtimes and tasks into `.config/mise/conf.d/one.toml` while leaving root `mise.toml` and `.config/hk.pkl` user-owned.
- **Embedded browser Dashboard (`one serve`) / 内嵌本机浏览器面板**：No standalone desktop installer. Run `one serve` to open a loopback React UI for browsing workspaces, adding modules, and managing workspace/module environment variables and shared credentials in one searchable grouped table.
- **Agent-native & mirror-ready / 为 AI Agent 与国内网络深度优化**：Predictable commands, structured `-o json` envelopes, built-in Agent Skills, SSH-friendly browser login (`one login --no-browser`), and `one mirror` presets for Node/Go/Python/Flutter and tool downloads without polluting CI or private npm registries.

| Capability / 能力 | One CLI | `mise` alone | Turborepo / Nx | Infisical CLI |
| --- | --- | --- | --- | --- |
| Polyglot workspaces (`pnpm` + `go.work` + `uv` + `flutter`) | Native composition, zero lock-in | Runtimes & tasks only | JS-first or heavy config | — |
| Multi-service interactive TUI (`one run`) | Built-in Process Compose TUI | Stream output | Stream / TUI | — |
| Monorepo hierarchical secrets (`/` → `/apps/web`, zero `.env`) | Native + unified browser table | Via external plugins | — | Per-folder flags/configs |
| Local browser UI (`one serve`) | Embedded in ~20 MB binary | — | — | Web SaaS / Self-hosted UI |
| Domestic runtime & tool mirrors (`one mirror`) | Scoped presets, CI-safe | Manual env vars | — | — |

---

## Install / 安装

### Homebrew (macOS & Linux)

```sh
brew install 1cli-team/tap/one
```

### Shell (macOS & Linux)

```sh
curl -fsSL https://1cli.dev/install.sh | bash
```

### PowerShell (Windows)

```powershell
irm https://1cli.dev/install.ps1 | iex
```

> Release archives and `checksums.txt` for darwin/linux/windows are published on [GitHub Releases](https://github.com/1cli-team/one-cli/releases/latest). Upgrade existing non-Homebrew installs anytime with `one upgrade`.
>
> 各平台归档与 `checksums.txt` 均发布在 [GitHub Releases](https://github.com/1cli-team/one-cli/releases/latest)。非 Homebrew 安装可随时执行 `one upgrade` 升级，Homebrew 安装执行 `brew upgrade one`。

---

## Quickstart / 30 秒快速上手

```sh
# 1. Create a workspace and add modules / 创建工作区并添加模块
one create my-workspace
cd my-workspace
one add react-spa --name web --yes
one add go-api --name api --yes

# 2. Discover and run workspace tasks in the live TUI / 查看并启动工作区任务
one run --list
one run dev

# 3. Open the embedded local Dashboard / 打开内嵌本机浏览器面板
one serve

# 4. (Optional) Connect Infisical for zero-disk secrets / 连接 Infisical 启用零落盘密钥
one login
one env bind
one env set DATABASE_URL
```

A project can contain one or more workspaces. Each workspace declares its apps, services, and packages as modules in `[projects.*]` inside `one.manifest.toml`.

一个项目可以包含一个或多个工作区，每个工作区通过 `one.manifest.toml` 中的 `[projects.*]` 声明应用、服务和共享包模块。

---

## Workspace Dashboard / 工作区 Dashboard

```sh
one serve
one serve --port 8787 --open=false
```

Run `one serve` inside a workspace to open it directly in your browser, or run it elsewhere to browse all registered workspaces. The terminal prints a single-use loopback link for the local session; press `Ctrl+C` to stop.

在工作区目录运行 `one serve` 会直接打开该工作区；在其他目录启动会显示所有已登记工作区。终端输出本机专用的一次性链接，按 `Ctrl+C` 停止服务。

### Local Data / 本机数据

One stores workspace registrations, UI preferences, mirror presets, and Infisical sessions/bindings in `$ONE_HOME/data/one.db` (default `~/.one/data/one.db`). Project manifests stay in each repository; secret values stay in Infisical.

工作区登记、界面偏好、镜像源、Infisical 会话及账号绑定统一保存在 `$ONE_HOME/data/one.db`（默认 `~/.one/data/one.db`）。项目清单随仓库保存，密钥明文由 Infisical 托管，不落盘到仓库。

---

## Zero-Disk Secrets & SSH Login / 零落盘密钥与 SSH 远程登录

`one run` and `one exec` fetch secrets at runtime along each module's inheritance chain (`/` → `/apps/web`), keeping plaintext `.env` files off disk.

`one run` 与 `one exec` 在运行时按模块继承链（`/` → `/apps/web`）拉取变量注入进程内存，不在本地磁盘生成明文 `.env`。

```sh
one login                 # Local browser login / 本机浏览器登录
one login --no-browser    # SSH / headless remote login / SSH 远程登录（无需端口转发）
one whoami                # Check active session / 查看当前登录状态
one logout                # Clear local session / 退出登录
```

In SSH sessions, `one login` automatically selects `--no-browser` mode: open the displayed URL in your local browser, sign in to Infisical (use `--site-url` for self-hosted instances), and paste the CLI login token into the remote terminal's hidden prompt. Sessions are stored in the user-restricted local SQLite database with no system keyring dependency and expire after 10 minutes during login.

在 SSH 会话中 `one login` 会自动启用 `--no-browser` 模式：在本地电脑浏览器打开终端显示的链接并登录 Infisical（自建实例可加 `--site-url`），再将令牌粘贴到远端终端的隐藏输入框，无需端口转发与系统钥匙环。

---

## Download Mirrors / 下载镜像加速

Configure mirrors separately for language runtimes/packages (`env`) and One's own tool downloads (`tools`) — persisted in `~/.one/data/one.db` without touching repository configs or CI pipelines.

将语言运行时/依赖源（`env`）与工具下载源（`tools`）独立管理并保存在 `~/.one/data/one.db`，不污染仓库配置或 CI 流水线。

```sh
one mirror                           # Interactive selector / 交互选择分组与预设
one mirror env use public            # Public mirrors (npmmirror / goproxy.cn / TUNA / CFUG)
one mirror env use huawei            # Huawei Cloud mirrors / 华为云镜像
one mirror tools use gh-proxy        # Accelerate mise & Process Compose downloads / 工具下载加速
one mirror status                    # Inspect active sources & overrides / 查看当前来源与覆盖项
one mirror env test                  # Probe runtime & package reachability / 检测环境与依赖连通性
one mirror tools test                # Probe mise & Process Compose / 检测工具下载连通性
one mirror env reset                 # Reset env mirrors / 仅重置环境与依赖源
one mirror tools reset               # Reset tool mirrors / 仅重置工具下载源
```

<details>
<summary>Mirror presets & precedence rules / 镜像源对照表与优先级说明</summary>

| Group / 分组 | Target / 用途 | `public` | `huawei` |
| --- | --- | --- | --- |
| `env` | Node.js | npmmirror | Huawei Cloud / 华为云 |
| `env` | npm / pnpm packages / 依赖包 | npmmirror | Huawei Cloud / 华为云 |
| `env` | Go SDK | Aliyun / 阿里云 | Aliyun / 阿里云 |
| `env` | Go modules / 模块 | Goproxy.cn | Huawei Cloud / 华为云 |
| `env` | Python packages / 依赖包 | TUNA / 清华 | Huawei Cloud / 华为云 |
| `env` | Dart / Flutter | CFUG | CFUG |

- `env` and `tools` are independent; selection and reset work offline before `mise` is installed. All mutating subcommands support `--dry-run`, and `-o json` emits `one-cli/mirror/v2`.
- `tools` provides `gh-proxy` for `mise` bootstrap and Process Compose public release files, release metadata, and its aqua registry entry while preserving checksums and signatures. Unrelated GitHub requests are untouched, and existing URL rewrite rules or detected GitHub credentials keep Process Compose on its existing source.
- Explicit environment variables, `mise` settings, package-manager registries, and private scoped npm registries always take precedence over presets (`one mirror status` reports preserved overrides). Go `.sha256` verification stays on `dl.google.com`; Python/uv and Bun/Deno binaries retain native sources.
- Compatibility: `one mirror use public|huawei` sets `env` only; ungrouped `list`, `status`, `test`, and `reset` act on both groups.

`env` 与 `tools` 独立生效，未安装 `mise` 时也可离线切换和重置；修改命令支持 `--dry-run`，`-o json` 输出 `one-cli/mirror/v2`。显式环境变量、`mise` 配置、包管理器源及 npm 私有 scope 源始终优先于预设（`one mirror status` 会标出保留项）。`gh-proxy` 仅限 `mise` 与 Process Compose 公开下载并保留校验和与签名，不改写其他 GitHub 请求。

</details>

---

## Multi-Language Workspaces / 多语言工作区支持

One supports Node.js, TypeScript, Go, Python (`uv`), Bun, Deno, Flutter, and native Swift (macOS / iOS) modules in the same workspace:

- **Node.js / Bun / Deno**: Share the root `pnpm-workspace.yaml` (`workspace:*` for local packages).
- **Go**: Share the root `go.work` workspace.
- **Python**: Share a `uv` workspace with root `uv.lock` and `.venv`; tasks live under `[tool.one.tasks.<name>]` or `[project.scripts]` in `pyproject.toml`.
- **Flutter**: Share the root `pubspec.yaml` pub workspace with tasks in `Taskfile.yml`.
- **Swift (macOS / iOS)**: Native [macOS window app](packages/templates/swift-macos-app), [macOS menu-bar utility](packages/templates/swift-menubar-app), and [iOS app](packages/templates/swift-ios-app) templates using Xcode's Swift toolchain and Task builds.

Managed runtimes and discovered tasks are pinned in `.config/mise/conf.d/one.toml` while root `mise.toml` and `.config/hk.pkl` remain user-owned.

<details>
<summary>Runtime examples (Bun, Deno, Python, Flutter) / 各运行时命令示例</summary>

```sh
# Bun, Deno & Python modules
one add bun-api --name bun-service --yes
one add deno-api --name deno-service --yes
one add python-api --name python-service --yes
one add python-lib --name shared-utils --yes
one run check
one run dev -p python-service

# Pin exact runtime versions after editing tasks or local deps
one init mise --bun-version 1.2.0 --python-version 3.13

# Flutter modules
one add flutter-app --name mobile --yes
one add flutter-lib --name shared-ui --yes
one dev -p mobile -- -d chrome
one test -p mobile
one build -p mobile
one run platforms -p mobile -- --platforms android,ios
one build -p mobile -- apk
```

- Each of Bun, Deno, and Python ships both an API starter (`*-api`) and a library starter (`*-lib`).
- For Python local dependencies, declare the package in `project.dependencies` and set `package-name = { workspace = true }` under `tool.uv.sources`.
- For Flutter, commit the root `pubspec.lock`, use `one init mise --flutter-version X.Y.Z` to change SDK versions, and run `one run platforms -p <app>` when generating native platform folders.

</details>

---

## Agent Entry Points & Skills / AI 入口与内置技能

Coding agents should treat the installed CLI as the source of truth and inspect `AGENTS.md` and `one.manifest.toml` before modifying modules:

```sh
one help --all
one templates -o json
one run --list -o json
```

- Parse `-o json` responses by `schema`, `error.code`, and `context`.
- `one skills`, `one mise`, and `one hk` preserve upstream command output.
- Templates and official One skills ship embedded in the CLI binary. New workspaces install embedded skills and register their GitHub source in the standard skills lock file; existing workspaces can run `one init skills --dry-run` / `one init skills`, update via `one skills update --project`, or batch-install stack recommendations with `one init skills --install-recommend`. See [packages/agent-skills/README.md](packages/agent-skills/README.md).

---

## Repository / 仓库结构

| Path / 路径 | Responsibility / 职责 |
| --- | --- |
| `packages/cli` | Go CLI executable, Cobra commands, TUI & self-update / 命令行入口与终端交互 |
| `packages/one-core` | Shared transport-neutral domain, use cases & Infisical plugin / 共享业务与插件能力 |
| `services/dashboard` | Embedded loopback HTTP API & plugin host / 内嵌本机 HTTP 服务 |
| `apps/dashboard` | React + Base UI browser Dashboard / 浏览器工作区管理界面 |
| `apps/website` | Next.js static homepage (`1cli.dev`) / 静态官网 |
| `packages/templates` | Built-in module templates (React, Next.js, Fumadocs, Go, NestJS, Python, Flutter, Swift, Electron, Expo…) / 内置模块模板 |
| `packages/agent-skills` | Maintained AI agent skills embedded in builds / 内置 AI 技能源码 |

Architecture boundaries: [ARCHITECTURE.md](ARCHITECTURE.md) · Development guide: [AGENTS.md](AGENTS.md), [CONTRIBUTING.md](CONTRIBUTING.md) · Releases: [RELEASING.md](RELEASING.md) (`mise run release`).

## License / 许可证

[MIT](LICENSE)
