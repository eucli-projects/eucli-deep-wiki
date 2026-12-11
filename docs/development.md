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

## 静态检查与密钥扫描

静态规则唯一来源是仓库根 `.golangci.yml`；密钥扫描继承官方规则，配置在仓库根 `.gitleaks.toml`。

```powershell
go -C .dev-tools run ./general-verification-tools/verify-static-lint -root ..   # 六个模块的 golangci-lint、go vet 与 GOWORK=off 双侧独立编译
go -C .dev-tools run ./general-verification-tools/verify-secret-scan -root ..   # 工作区、暂存区与全量历史密钥扫描
```

两个原子均可单独直调，详细参数与输出约定见各自 README。

## 动作编排（eucli-run）

`eucli-run.json` 把验证拆成可单独直调的原子，并用薄封装按动作名编排：

```powershell
eucli-run run eucli-deep-wiki verify-static   # atom-static-lint + atom-secret-scan + atom-version-check
eucli-run run eucli-deep-wiki verify-unit     # 全部 atom-test-* 原子
```

`atom-*` 动作可单独运行；薄封装统一从 `eucli-run.json` 解析动作并按顺序调度，透传非零退出码。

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
<!-- edm-dep: eucli-run.json @ c6e78a40f311 -->
