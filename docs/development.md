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

## 静态检查与密钥扫描

静态规则唯一来源是仓库根 `.golangci.yml`；密钥扫描继承官方规则，配置在仓库根 `.gitleaks.toml`。

```powershell
go -C .dev-tools run ./general-verification-tools/verify-static-lint -root ..   # 六个模块的 golangci-lint、go vet 与 GOWORK=off 双侧独立编译
go -C .dev-tools run ./general-verification-tools/verify-secret-scan -root ..   # 工作区、暂存区与全量历史密钥扫描
```

两个原子均可单独直调，详细参数与输出约定见各自 README。

## 隔离实例端到端验证

真实服务端交给本机 `eucli-inst` 托管，真实命令行只经网络访问；编译产物、参考仓库与
连接配置全部落在系统临时目录，结束后停机并核对端口、租约与仓库工作区。

```powershell
go -C .dev-tools run ./general-verification-tools/verify-inst-server -root ..   # 隔离实例冷启动、鉴权、业务全链路与零污染
```

接入清单与模板见 [launch/README.md](../launch/README.md)，验证细节见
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

`eucli-run.json` 把验证拆成可单独直调的原子，并用薄封装按动作名编排：

```powershell
eucli-run run eucli-deep-wiki verify-fast        # verify-static + atom-test-property + atom-test-devtools
eucli-run run eucli-deep-wiki verify-static      # atom-static-lint + atom-secret-scan + atom-version-check
eucli-run run eucli-deep-wiki verify-unit        # 全部 atom-test-* 原子
eucli-run run eucli-deep-wiki verify-instances   # atom-inst-server
eucli-run run eucli-deep-wiki verify-all         # verify-static + verify-unit + verify-instances + atom-inst-testdata
eucli-run run eucli-deep-wiki ci-status          # 查看最近 5 次云端 CI 状态
eucli-run run eucli-deep-wiki ci-watch -- <id>   # 按 30 秒安全间隔跟踪指定 CI Run（透传退出码）
```

`atom-*` 动作可单独运行；薄封装统一从 `eucli-run.json` 解析动作并按顺序调度，透传非零退出码。
`testdata-list` 单独暴露生成器能力清单，`atom-inst-testdata` 暴露测试数据全生命周期验收。

在 Linux / macOS 下可直接通过配套 Bash 入口调度同样的原子与薄封装动作：

```bash
./.dev-tools/run-actions.sh --list
./.dev-tools/run-actions.sh verify-static
./.dev-tools/run-actions.sh verify-unit
```

## 双平台云端 CI

仓库通过 [`.github/workflows/ci.yml`](../.github/workflows/ci.yml) 在 `ubuntu-latest` 与 `windows-latest` 上运行相同的静态检查、密钥扫描、版本校验、全量单元/属性/契约测试与工具测试，并交叉构建 `windows-x86_64`、`linux-x86_64`、`linux-aarch64` 三平台的 `eucli-deep-wiki-server` 与 `eucli-dw` 二进制产物。

## 零耦合独立编译校验

```powershell
cmd /c "set GOWORK=off && cd server && go build ./..."
cmd /c "set GOWORK=off && cd cli && go build ./..."
```

## 打包（原始发布包）

```powershell
go -C tools/pack run .
```

<!-- edm-dep: go.work @ adfb82454a0a -->
<!-- edm-dep: eucli-run.json @ 72534b01c951 -->
