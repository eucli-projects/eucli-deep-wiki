> 归属：[仓库总入口](../README.md)

# tools：仓内打包与版本校验工具

本目录存放服务仓自带的构建打包与版本检查 Go 工具，由根目录 `eucli-run.json` 统一登记调用。

## 已入住工具

| 目录 | 干嘛的 | 调用入口 |
| --- | --- | --- |
| `pack/` | 打包 `eucli-deep-wiki` 原始发布 ZIP（仅含编译产物与打包配置，绝不包含 `launch.local.json`），输出路径与 SHA-256 | `go -C tools/pack run .`（或 `eucli-run run eucli-deep-wiki package`） |
| `version/` | 校验版本事实源 `server/internal/release/release.json` 与相关清单一致性 | `go -C tools/version run .`（或 `eucli-run run eucli-deep-wiki version-check`） |

<!-- edm-dep: eucli-run.json @ bee97b956046 -->
