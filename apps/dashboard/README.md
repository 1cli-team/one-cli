# One Dashboard

在仓库根目录运行 `mise run dev` 即可从源码打开 Dashboard。安装 One 后运行 `one serve`。在已有工作区内启动会打开其概览，在其他目录启动会显示工作区列表。使用 `--open=false` 可让终端只打印启动链接，Ctrl+C 关闭服务。

Run `mise run dev` at the repository root to open the Dashboard from source, or `one serve` after installing One. Launching inside a workspace opens its overview. From another directory, it opens the workspace list. Use `--open=false` to print the launch link and Ctrl+C to stop the server.

## 构建与运行 / Build and runtime

`mise run build-web` 将 React 静态资源写入 `services/dashboard/dist`。构建 CLI 时，Go 将它们和同源 HTTP API 一起嵌入 `one`。服务只监听本机回环地址，浏览器使用终端启动链接建立会话。CLI 和 Dashboard 通过 One Core 共用 `$ONE_HOME/data/one.db`，默认路径为 `~/.one/data/one.db`。

`mise run build-web` writes the React assets to `services/dashboard/dist`. The Go build embeds them alongside the same-origin HTTP API in the `one` executable. The server listens on loopback, and the terminal launch link establishes the browser session. The CLI and Dashboard share One Core's SQLite database at `$ONE_HOME/data/one.db`, which defaults to `~/.one/data/one.db`.
