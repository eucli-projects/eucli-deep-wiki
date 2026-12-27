> 归属：[开发工具区](../README.md)

# general-verification-tools：本仓长期验证工具

本目录按测试主题存放 `eucli-deep-wiki` 专属可单独运行的验证原子（通用测试底座原子位于 [../cmd/](../README.md)）；所有原子之上由 `eucli-run.json` 与 `cmd/run-actions` 薄封装按动作名自由编排。

## 当前入住工具

| 工具 | 干嘛的 | 什么时候必读 |
| --- | --- | --- |
| [verify-static-lint](verify-static-lint/README.md) | 六个 Go 模块的 `gofmt`、模块级 `.golangci.yml`、`go vet` 与 `GOWORK=off` 双侧独立编译硬校验 | 运行静态门禁或新增 Go 模块时 |
| [verify-secret-scan](verify-secret-scan/README.md) | `gitleaks` 工作区、暂存区与全量历史密钥扫描 | 提交前自检或核对密钥扫描规则时 |
| [verify-doc-check](verify-doc-check/README.md) | `edm` 文档结构、根 `README.md` 一跳直达硬门禁与依赖锚点严格体检 | 改动文档结构、新增 README 或提交前自检时 |
| [verify-isolation](verify-isolation/README.md) | 完整隔离自检器：同机双实例并发隔离、端口冲突拒绝、命令行/环境变量优先级、零宿主机越界与停机清零 | 改动启动参数、端口监听、数据目录解析或提交前门禁时 |
| [verify-inst-server](verify-inst-server/README.md) | 零外部依赖直接拉起隔离真实服务端，用真实命令行完成隔离实例端到端验收 | 改动服务启动、鉴权、画像或命令行业务链路时 |
| [verify-testdata](verify-testdata/README.md) | 测试数据生成器的全生命周期验收，并用隔离实例承接生成数据 | 改动生成器、生成契约或需要真机验收测试数据时 |

## 公共约定

- 每个工具自带独立 `README.md`，只读验证，不向仓库写入产物。
- 原子可单独直调；`verify-static` 等薄封装只按动作名引用 `eucli-run.json` 中登记的原子，不内嵌验证逻辑。
- 任一原子失败即非零退出，由薄封装原样透传。
