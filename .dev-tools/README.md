> 归属：[仓库总入口](../README.md)

# .dev-tools：开发工具区

本目录是独立 Go 模块 `devtools`（由仓库根 `go.work` 纳入），存放仓库级长期开发工具与分支适配器配置，与产品源码分离。产品模块禁止导入本模块。

## 已入住内容

| 内容 | 干嘛的 | 什么时候必读 |
| --- | --- | --- |
| [dev-preview](dev-preview/README.md) | 独立隔离预览启动器：自动编译、按预设灌入测试数据、完成健康与鉴权探活并输出单行就绪 JSON，退出自动回收 | 一键拉起零污染隔离服务端预览或联调时 |
| [eucli-testdata](eucli-testdata/README.md) | 外部目录测试数据生成器：必备基底 + 主题原子 + 场景预设，固定种子确定复现 | 为实例验收、人工/AI 排障或规模演练准备数据时 |
| [common](common/README.md) | 零外部依赖共享底座：包含 `localinst`（自隔离实例托管与零污染比对）、`gitserve`（自签名 TLS 只读 Git 服务）与 `testdataspec`（测试数据契约） | 维护或新增依赖隔离实例的验证与开发工具时 |
| [ci-route](ci-route/README.md) | 重型验证默认云端 CI 路由器：核验分支已推送后自动接管或触发 GitHub Actions CI（低频 30 秒等待），未推送时提示推送或改用 `*-local` | 理解 `verify-all` / `verify-instances` 默认路由云端 CI 的逻辑时 |
| [general-verification-tools](general-verification-tools/README.md) | 长期验证原子：多模块静态检查、静态密钥扫描、静态文档体检、完整隔离自检、隔离实例端到端验收与测试数据全生命周期验收 | 运行静态门禁、提交前自检或新增验证原子时 |
| `adapter.toml`（契约 4） | 供 `eucli-cf` 在开分支时读取，按模板 `launch/launch.example.json` 渲染生成当前分支专用的 `launch/launch.local.json`（不进 Git） | 调整开分支自动生成规则时 |
| `run-actions.ps1` / `run-actions.sh` | 按动作名顺序调度 `eucli-run.json` 中登记的命令并透传非零退出码（Windows / Linux 双端入口） | 维护 `verify-static` / `verify-unit` / `verify-fast` / `verify-*-local` 薄封装时 |

`adapter.toml` 的配置项语义见 [launch/README.md](../launch/README.md)。

<!-- edm-dep: .dev-tools/adapter.toml @ bfd8ee8e79f4 -->
