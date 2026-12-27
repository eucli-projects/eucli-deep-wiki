> 归属：[仓库总入口](../README.md)

# .dev-tools：开发工具区

本目录是独立纯标准库 Go 模块 `devtools`（零第三方依赖，由仓库根 `go.work` 纳入），存放仓库级长期开发工具、测试底座原子与分支适配器配置，与产品源码分离。产品模块禁止导入本模块；同级 `cmd/*` 与 `general-verification-tools/*` 禁止互相导入，公共能力沉淀在 [common/](common/README.md)。

## 已入住内容

| 内容 | 干嘛的 | 什么时候必读 |
| --- | --- | --- |
| [common](common/README.md) | 零外部依赖共享底座：包含业务支撑（`localinst`、`gitserve`、`testdataspec`）与测试底座支撑（`toolutil`、`actionrunner`、`ciroute`、`sandbox`） | 维护或新增隔离验证与开发工具时 |
| [dev-preview](dev-preview/README.md) | 独立隔离预览启动器：自动编译、按预设灌入测试数据、完成健康与鉴权探活并输出单行就绪 JSON，退出自动回收 | 一键拉起零污染隔离服务端预览或联调时 |
| [eucli-testdata](eucli-testdata/README.md) | 外部目录测试数据生成器：必备基底 + 主题原子 + 场景预设，固定种子确定复现 | 为实例验收、人工/AI 排障或规模演练准备数据时 |
| [cmd/run-actions](cmd/run-actions/README.md) | 跨平台纯 Go 动作执行器：按 `eucli-run.json` 顺序编排并防循环调用，透传首个非零退出码 | 维护组合验证入口或排查动作串行调度时 |
| [cmd/ci-route](cmd/ci-route/README.md) | 重型验证默认云端 CI 路由器：核验分支已推送后自动接管或触发 GitHub Actions CI（低频 30 秒等待），未推送时提示推送或改用 `*-local` | 理解 `verify-all` / `verify-instances` 默认路由云端 CI 的逻辑时 |
| [cmd/verify-ssot](cmd/verify-ssot/README.md) | 跨清单版本一致性通用基线与单一事实源按仓定制引导原子 | 校验多清单版本单一事实源并核查跨边界一致性时 |
| [cmd/verify-lint-baseline](cmd/verify-lint-baseline/README.md) | 递归多栈（Rust/TS/Python）严格 Lint 配置基线（`LINT-09/10/11`）与定制引导原子 | 核对多栈严格 Lint 配置与多子包扩展覆盖时 |
| [cmd/verify-timeout-baseline](cmd/verify-timeout-baseline/README.md) | 全仓 Go 与 JS/TS 一刀切硬编码超时基线（`AP-01`）与定制引导原子 | 拦截裸写硬编码超时字面量并核查超时与活性管理时 |
| [cmd/verify-test-system](cmd/verify-test-system/README.md) | 测试与治理体系合规元自检原子（含 `CI-01/02`、`SIZE-01`、`TPL-01`、`ISO-*`） | 校验仓库测试与治理体系自身是否遵守全部硬规范时 |
| [cmd/verify-repro-build](cmd/verify-repro-build/README.md) | 双目录独立缓存逐字节 SHA-256 可复现构建验收原子（覆盖 `server` 与 `cli`） | 校验构建参数可复现性与工作区零污染时 |
| [cmd/verify-benchmark](cmd/verify-benchmark/README.md) | 预热多轮中位数/P95 与基线回归性能验收原子 | 验证绝对耗时上限或防止性能静默退化时 |
| [general-verification-tools](general-verification-tools/README.md) | 本仓专属长期验证原子：多模块静态检查、静态密钥扫描、静态文档体检、完整隔离自检、隔离实例端到端验收与测试数据全生命周期验收 | 运行静态门禁、提交前自检或新增验证原子时 |
| `adapter.toml`（契约 4） | 供 `eucli-cf` 在开分支时读取，按模板 `launch/launch.example.json` 渲染生成当前分支专用的 `launch/launch.local.json`（不进 Git） | 调整开分支自动生成规则时 |

## 按仓定制占位入口

以下 5 颗保留占位与本仓实际业务边界对应，通过 `verify-placeholders` 接入 `verify-instances-local`；运行即打印适用条件、补全方向与丢弃说明（均支持 `--json`）：

| 占位入口 | 对应场景 |
| --- | --- |
| [cmd/verify-data-migration](cmd/verify-data-migration/README.md) | 本地持久化配置/索引/状态跨版本演进与损坏恢复 |
| [cmd/verify-subprocess-safety](cmd/verify-subprocess-safety/README.md) | 业务派生 `git` 子进程限流与进程树安全终止 |
| [cmd/verify-security-policy](cmd/verify-security-policy/README.md) | 路径穿越、输入清洗与权限过滤安全策略判定 |
| [cmd/verify-build-cache](cmd/verify-build-cache/README.md) | 云端 CI 与发版流 Go 构建缓存配置与同仓互通 |
| [cmd/verify-path-centralization](cmd/verify-path-centralization/README.md) | 配置、数据、缓存与状态文件路径函数化归口（去硬拼接） |

`adapter.toml` 的配置项语义见 [launch/README.md](../launch/README.md)。

## 自测

```text
go -C .dev-tools test -count=1 ./...
```

<!-- edm-dep: .dev-tools/adapter.toml @ bfd8ee8e79f4 -->
