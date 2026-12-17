# Releasing One CLI / 发布 One CLI

Run the release tasks from `master` at the current `origin/master` commit. Prepare bilingual release notes and authenticate GitHub CLI with permission to upload repository releases. GoReleaser 2.18.0 packages the compiled Dashboard with the CLI.

在与 `origin/master` 同步的 `master` 分支运行发布任务。准备中英文发布说明，使用有仓库发布权限的 GitHub CLI 账号。GoReleaser 2.18.0 将浏览器 Dashboard 随 CLI 一起打包。

```sh
mise run release -- plan patch
mise run release -- build patch --notes /absolute/path/release-notes.md
mise run release -- publish --from /absolute/path/release.json
```

Use `minor` or `major` for a larger increment. To build and publish in one invocation, run `mise run release -- publish patch --notes /absolute/path/release-notes.md`.

可用 `minor` 或 `major` 指定版本增量。构建并发布可一次运行 `mise run release -- publish patch --notes /absolute/path/release-notes.md`。

1. `plan` selects the next stable version from remote tags or resumes an existing release at its original source SHA. 规划阶段根据远端稳定 tag 选择版本，续发使用原始源码 SHA。
2. `build` checks a clean source copy under `.cache/releases`, builds the web assets, embeds them in the Go CLI, and verifies archives, binary build metadata, smoke checks and checksums. Keep the generated `release.json` and its original directory for retries. 构建阶段在干净副本中检查、构建前端并嵌入 CLI，核对归档、二进制构建信息、冒烟检查和校验和。保留原始目录和 `release.json` 以便续发。
3. `publish` pushes the pinned tag, creates a draft, uploads five platform archives and `checksums.txt`, then downloads all six assets and compares SHA256. The publisher checks the draft identity and asset metadata again before publishing as Latest, then updates `Formula/one.rb` in `1cli-team/homebrew-tap` with the verified version and checksums. 发布阶段推送固定 tag、创建草稿、上传并下载校验全部六个附件。再次核对草稿和附件身份后公开并设为 Latest，随后使用已校验的版本号与校验和同步更新 `1cli-team/homebrew-tap` 中的 `Formula/one.rb`。

The archives are `one-cli_darwin_amd64.tar.gz`, `one-cli_darwin_arm64.tar.gz`, `one-cli_linux_amd64.tar.gz`, `one-cli_linux_arm64.tar.gz` and `one-cli_windows_amd64.zip`. Verify downloads with `sha256sum -c checksums.txt` or an equivalent SHA256 tool.

遇到中断，优先使用原构建记录重试。已经公开的版本按当前发布附件清单核对，异常附件需人工处理。共享发布凭据可通过 `one exec --global` 注入发布进程。

After an interruption, resume with the original build record. Published releases are verified against the release asset inventory; investigate unexpected published assets before proceeding. Shared release credentials can be injected through `one exec --global`.
