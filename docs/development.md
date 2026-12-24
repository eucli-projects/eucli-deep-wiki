> 归属：[文档总索引](README.md)

# 开发、构建与测试

本仓库通过 `go.work` 组合 `server/`、`cli/`、`guard/`、`tools/` 与 `.dev-tools/` 等独立 Go 模块，但发布与构建必须保持两侧**零耦合**。应用自述清单以 `fw-app.json` 为准，登记动作以 `eucli-run.json` 为准。

多实例并行调试服务端见 [launch/README.md](../launch/README.md)，打包与版本工具见 [tools/README.md](../tools/README.md)，开发工具见 [.dev-tools/README.md](../.dev-tools/README.md)。

## 全量测试与契约门禁

```powershell
go -C server test ./...
go -C cli test ./...
go -C guard test ./...              # 端到端契约守护者（含独立构建与覆盖门禁）
go -C tools/version run .           # 校验版本号一致性
```

## 属性与模糊测试

服务端与命令行各自维护属性测试（`TestProperty*`）与模糊测试（`Fuzz*`），只使用 Go 标准库：

- 属性测试用固定种子的 `math/rand/v2` 生成随机输入，常规回归完全确定；需要放开探索时用
  `EUCLI_DW_PROPERTY_SEED` 覆写种子。
- 模糊测试的种子语料随常规测试一起回归；更深的探索用标准库 `-fuzz`，崩溃最小语料会写到
  `testdata/fuzz/`，修复后应固化为回归用例。

```powershell
go -C server test -count=1 -run "^(TestProperty|Fuzz)" ./...   # 服务端属性 + 模糊种子回归
go -C cli test -count=1 -run "^(TestProperty|Fuzz)" ./...      # 命令行属性 + 模糊种子回归

# 单独放开某个目标的短时模糊探索
go -C server test -run '^$' -fuzz '^FuzzVaultPathSafety$' -fuzztime=30s ./internal/vault
```

`atom-test-property` 原子同时跑两侧的上述回归，并已纳入 `verify-unit` 薄封装。

## 静态检查、密钥扫描与文档体检

静态规则唯一来源是仓库根 `.golangci.yml`；密钥扫描继承官方规则，配置在仓库根 `.gitleaks.toml`；文档体检基于 `edm` v0.4+ 执行严格一跳直达与依赖锚点校验。

```powershell
go -C .dev-tools run ./general-verification-tools/verify-static-lint -root ..   # 六个模块的 golangci-lint、go vet 与 GOWORK=off 双侧独立编译
go -C .dev-tools run ./general-verification-tools/verify-secret-scan -root ..   # 工作区、暂存区与全量历史密钥扫描
go -C .dev-tools run ./general-verification-tools/verify-doc-check -root ..     # 文档结构、根 README 一跳直达与 Git 依赖锚点严格体检
```

三个原子均可单独直调，详细参数与输出约定见各自 README。

## 隔离实例自检与端到端验证

无需任何外部租约中控，真实服务端与命令行直接经仓内自隔离参数（`-data-dir`、`-instance`、`-http-address 127.0.0.1:0`）在系统临时目录中拉起与销毁，本机与云端双平台 CI 共用同一套验证入口：

```bash
go -C .dev-tools run ./general-verification-tools/verify-isolation -root ..     # 完整隔离自检（同机双开、冲突拒绝、参数优先级、零越界与停机清零）
go -C .dev-tools run ./general-verification-tools/verify-inst-server -root ..   # 隔离实例冷启动、鉴权、业务全链路与零污染
```

参数优先级与手动多开用法见 [launch/README.md](../launch/README.md)，自检细节见
[verify-isolation](../.dev-tools/general-verification-tools/verify-isolation/README.md) 与
[verify-inst-server](../.dev-tools/general-verification-tools/verify-inst-server/README.md)。

## 测试数据生成器

测试数据即代码：源码仓只托管生成器，不提交成品静态样本。生成器只认显式 `-out` 目录，
必备基底、主题原子与场景预设三层同构，同参数同种子可精确复现。

```powershell
go -C .dev-tools run ./eucli-testdata list                                      # 能力清单与默认参数
go -C .dev-tools run ./eucli-testdata generate -out <外部目录> -preset showcase -seed 20261211
go -C .dev-tools run ./general-verification-tools/verify-testdata -root ..      # 全生命周期 + 隔离实例验收
```

主题原子（`basic-repo`、`multi-lang-repo`、`bulk-random`、`corrupt-config`）可独立直调，
生命周期支持全新铺底、`-append` 防重追加与 `-reset` 安全重置。详细命令与产物布局见
[eucli-testdata](../.dev-tools/eucli-testdata/README.md)，验收内容见
[verify-testdata](../.dev-tools/general-verification-tools/verify-testdata/README.md)。

## 动作编排（eucli-run）

`eucli-run.json` 把验证拆成可单独直调的原子，并按“**轻量本机秒跑、重活默认云端 CI、本机 `*-local` 随时兜底**”分层编排：

```powershell
# 轻量入口（默认本机秒跑）
eucli-run run eucli-deep-wiki verify-fast              # verify-static + atom-test-property + atom-test-devtools
eucli-run run eucli-deep-wiki verify-static            # atom-static-lint + atom-secret-scan + atom-doc-check + atom-version-check
eucli-run run eucli-deep-wiki verify-unit              # 全部 atom-test-* 原子

# 重型入口（默认通过 ci-route 路由到双平台云端 CI；未推送时给出明确指引，不擅自推草稿）
eucli-run run eucli-deep-wiki verify-instances         # 默认走云端 CI（完整隔离 + 真机验收）
eucli-run run eucli-deep-wiki verify-all               # 默认走云端 CI（全量双平台验证）

# 本机兜底入口（离线或在当前机器显式执行全量/真机验证）
eucli-run run eucli-deep-wiki verify-instances-local   # atom-verify-isolation + atom-inst-server + atom-inst-testdata
eucli-run run eucli-deep-wiki verify-all-local         # verify-static + verify-unit + verify-instances-local

# 只读 CI 查询
eucli-run run eucli-deep-wiki ci-status                # 查看最近 5 次云端 CI 状态
eucli-run run eucli-deep-wiki ci-watch -- <id>         # 按 30 秒安全间隔跟踪指定 CI Run（透传退出码）
```

`atom-*` 动作可单独运行；默认重型入口经 [.dev-tools/ci-route](../.dev-tools/ci-route/README.md) 路由到云端 CI，本机 `*-local` 动作与 `ci.yml` 共享同一批底层原子，互不嵌套。
`testdata-list` 单独暴露生成器能力清单，`atom-inst-testdata` 暴露测试数据全生命周期验收。

在 Linux / macOS 下可直接通过配套 Bash 入口调度同样的原子与薄封装动作：

```bash
./.dev-tools/run-actions.sh --list
./.dev-tools/run-actions.sh verify-static
./.dev-tools/run-actions.sh verify-unit
```

## 双平台云端 CI

仓库通过 [`.github/workflows/ci.yml`](../.github/workflows/ci.yml)（配置 `paths-ignore: ['**/*.md']`，纯文档改动跳过重型 CI）在 `ubuntu-latest` 与 `windows-latest` 上运行相同的静态检查、密钥扫描、文档体检（`verify-doc-check`）、版本校验、全量单元/属性/契约/工具测试，以及真机进程级的完整隔离自检（`verify-isolation`）、隔离服务端端到端验收（`verify-inst-server`）与测试数据全生命周期验收（`verify-testdata`），并交叉构建 `windows-x86_64`、`linux-x86_64`、`linux-aarch64` 三平台的 `eucli-deep-wiki-server` 与 `eucli-dw` 二进制产物；独立文档门禁 [`.github/workflows/doc-check.yml`](../.github/workflows/doc-check.yml) 调用 `eucli-projects/eucli-doc-manager/.github/workflows/reusable-doc-check.yml@main` 守护每次推送与 PR。

## 零耦合独立编译校验

```powershell
cmd /c "set GOWORK=off && cd server && go build ./..."
cmd /c "set GOWORK=off && cd cli && go build ./..."
```

## 打包（原始发布包）

```powershell
go -C tools/pack run .
```

## 发布（Release）

- **服务端商店应用（默认云端发布）**：手动触发 [`.github/workflows/release-app.yml`](../.github/workflows/release-app.yml)（底层调用 `eucli-projects/fast-window-release-workflows/.github/workflows/release-fw-app.yml@main`），自动执行版本校验、测试、原始包构建、商店化封装校验与发布，并更新 `eucli-projects/fast-window-plugins-download`：

  ```bash
  gh workflow run release-app.yml -f dry_run=true   # 预演（不上传、不写远端索引）
  gh workflow run release-app.yml                   # 正式发布
  ```

- **`eucli-dw` 命令行客户端（默认云端发布）**：手动触发 [`.github/workflows/release-cli.yml`](../.github/workflows/release-cli.yml)（底层调用 `eucli-projects/eucli-cli-release-workflows/.github/workflows/release-cli.yml@main`），交叉构建 `windows-x86_64` / `linux-x86_64` / `linux-aarch64` 产物发布至本仓 GitHub Releases 并自动更新 `eucli-projects/eucli-cli-release`：

  ```bash
  gh workflow run release-cli.yml -f dry_run=true   # 预演（不上传、不写远端索引）
  gh workflow run release-cli.yml                   # 正式发布
  ```

- **可选本地发布**：显式要求本地执行时分别复用对应领域发布仓 CLI 并通过 `--core <release-workflows>` 指向通用内核（`node <fast-window-release-workflows>/bin/fw-release.mjs app ...` / `node <eucli-cli-release-workflows>/bin/cli-release.mjs ...`）。

<!-- edm-dep: go.work @ adfb82454a0a -->
<!-- edm-dep: eucli-run.json @ bee97b956046 -->
