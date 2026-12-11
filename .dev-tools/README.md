> 归属：[仓库总入口](../README.md)

# .dev-tools：开发工具区

本目录是独立 Go 模块 `devtools`（由仓库根 `go.work` 纳入），存放仓库级长期开发工具与分支适配器配置，与产品源码分离。产品模块禁止导入本模块。

## 已入住内容

| 内容 | 干嘛的 | 什么时候必读 |
| --- | --- | --- |
| [general-verification-tools](general-verification-tools/README.md) | 长期验证原子：多模块静态检查与静态密钥扫描 | 运行静态门禁、提交前自检或新增验证原子时 |
| `adapter.toml`（契约 4） | 供 `eucli-cf` 在开分支时读取，按模板 `launch/launch.example.json` 渲染生成当前分支专用的 `launch/launch.local.json`（不进 Git） | 调整开分支自动生成规则时 |
| `run-actions.ps1` | 按动作名顺序调度 `eucli-run.json` 中登记的命令并透传非零退出码 | 维护 `verify-static` / `verify-unit` 薄封装时 |

`adapter.toml` 的配置项语义见 [launch/README.md](../launch/README.md)。

<!-- edm-dep: .dev-tools/adapter.toml @ bfd8ee8e79f4 -->
