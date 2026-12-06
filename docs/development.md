> 归属：[文档总索引](README.md)

# 开发、构建与测试

本仓库通过 `go.work` 组合 `server/`、`cli/`、`guard/` 等独立 Go 模块，但发布与构建必须保持两侧**零耦合**。应用自述清单以 `fw-app.json` 为准，登记动作以 `eucli-run.json` 为准。

多实例并行调试服务端见 [launch/README.md](../launch/README.md)，打包与版本工具见 [tools/README.md](../tools/README.md)。

## 全量测试与契约门禁

```powershell
go -C server test ./...
go -C cli test ./...
go -C guard test ./...              # 端到端契约守护者（含独立构建与覆盖门禁）
go -C tools/version run .           # 校验版本号一致性
```

## 零耦合独立编译校验

```powershell
cmd /c "set GOWORK=off && cd server && go build ./..."
cmd /c "set GOWORK=off && cd cli && go build ./..."
```

## 打包（原始发布包）

```powershell
go -C tools/pack run .
```

<!-- edm-dep: go.work @ ffced64fd50b -->
<!-- edm-dep: eucli-run.json @ ffced64fd50b -->
