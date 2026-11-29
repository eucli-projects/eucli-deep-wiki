# eucli-deep-wiki 适配器工具

实现 `eucli-code-factory` 契约 3（`.dev-tools/adapter.toml`）所需的 7 条命令，零第三方依赖：

- `deps`：准备共享区 Go 依赖缓存与分支依赖目录，并在各子模块执行 `go mod download`。
- `build`：以 `GOWORK=off CGO_ENABLED=0` 分别正式构建 `eucli-deep-wiki-server` 与 `eucli-dw`，写入 `EUCLI_CF_BUILD_DIR`。
- `start`：校验注入的实例身份后缀与端口，在 `EUCLI_CF_DATA_ROOT` 生成隔离配置并在后台拉起服务端，日志落盘到 `EUCLI_CF_DATA_ROOT/server.log`。
- `health`：探测 `/healthz` 并确认 `service-profile.json` 已就绪。
- `stop`：幂等结束当前实例进程并等待端口释放。
- `seed`：本服务无需外部基线数据，按契约返回 `not-applicable`。
- `test`：先对运行中的正式实例执行 HTTP 与 `eucli-dw` 命令行联调校验，再依次运行 `server`、`cli`、`guard`、`tools/pack`、`tools/version` 的全部自动化测试。

## 发布打包子命令

`package` 是面向发布胶水的第 8 个子命令（不在适配器契约内），调用方式：

```text
eucli-cf exec -- go -C .dev-tools/adapter run ./cmd/adapter package
```

它复用 `EUCLI_CF_WORKTREE`、`EUCLI_CF_BUILD_DIR`、`EUCLI_CF_DEPS_STORE` 三个注入变量，在当前分支自己的运行区内完成打包：

- 产出区 `EUCLI_CF_BUILD_DIR/release-out`：只留唯一 ZIP 成品，等待临时分支退役时销毁；
- 临时区 `EUCLI_CF_BUILD_DIR/release-tmp`：通过 `TEMP` / `TMP` / `TMPDIR` / `GOTMPDIR` 钉死 `tools/pack` 的临时目录，打包结束立即清除，全程不写 C 盘临时区；
- 标准输出只输出**单行**成品 JSON（不套 `{ "status": "ok", "data": ... }`）：

```json
{"appId":"eucli-deep-wiki","version":"0.1.3","zipName":"...zip","zipPath":"...","sha256":"...","sizeBytes":12345}
```

失败时标准错误输出可读原因并以退出码 `1` 结束。原有 7 个子命令的输出契约保持完全不变。

## `run-ephemeral.mjs`：临时分支隔离调度

`eucli-run.json` 的动作通过 `.dev-tools/adapter/run-ephemeral.mjs` 调度，仅依赖 Node 内置模块，不写任何磁盘文件。它把打包与测试全部放进 `eucli-cf` 临时分支，主源码树与 C 盘临时区零写入：

- `package`：开 `000-ephemeral/pkg-<时间>-<进程号>` 临时分支 → 在分支内执行 `package` 子命令 → 成功时把 `branch` 合并进成品 JSON 输出且**不退役分支**（交给发布流程收尾）；任一步失败立即退役该分支并以退出码 `1` 退出。
- `package-cleanup [branch]`：传入分支时仅接受 `000-ephemeral/pkg-` 前缀并退役它；省略时列出 `eucli-cf status` 里全部遗留的打包分支逐一退役，输出 `{"status":"ok","retired":[...]}`。
- `server-test` / `cli-test` / `guard-test`：开 `000-ephemeral/test-<时间>-<进程号>` 临时分支，在分支内执行对应模块的 `go test ./...`（输出实时透传），无论成败都在收尾时无条件退役分支。

```text
node .dev-tools/adapter/run-ephemeral.mjs package
node .dev-tools/adapter/run-ephemeral.mjs package-cleanup 000-ephemeral/pkg-xxxx
node .dev-tools/adapter/run-ephemeral.mjs server-test
```

## 调用方式

由 `eucli-cfd` 通过 `.dev-tools/adapter.toml` 调用，所有输入均来自 `EUCLI_CF_*` 环境变量；标准输出仅输出单个契约 JSON，日志全部写往标准错误。
