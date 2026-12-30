# Eucli Deep Wiki

集中托管本地「只读参考代码库」的服务端与独立命令行套件（Go 多模块工作区，Fast Window v5 `service-app`）。

**职责与核心边界**
- **两个互不相干的程序**：`eucli-deep-wiki-server`（长期运行服务端，负责同步参考仓并提供 HTTP 内容/管理接口）与 `eucli-dw`（临时执行的命令行客户端，通过网络查询与管理）。
- **零共享代码**：`server/` 与 `cli/` 是完全独立的 Go 模块，互不引用、各自独立构建，唯一公共约定由外部契约守护者 `guard/` 校验。
- **单向网络隔离**：`eucli-dw` 只认服务端地址与 API Key，绝不接触服务端本机文件或配置；发版事务由 GitHub Actions 云端发布工作流（分别调用 `eucli-projects/fast-window-release-workflows` 与 `eucli-projects/eucli-cli-release-workflows`）负责。

## 场景速查（先用现成工具，不另起炉灶）

- **本地起隔离预览服务端**：用 [dev-preview](.dev-tools/dev-preview/README.md) 一键拉起零污染隔离实例（自动编译、按预设灌数、输出就绪 JSON 并自动回收），不散装起进程。
- **造受控测试数据**：优先用 [eucli-testdata](.dev-tools/eucli-testdata/README.md) 向外部目录铺设测试数据（必备基底 + 主题原子 + 预设叠层），缺场景往生成器里补。
- **改动验收**：统一走 `eucli-run.json` 动作（经纯 Go [run-actions](.dev-tools/cmd/run-actions/README.md) 跨平台调度：轻检跑本机 `verify-static` / `verify-unit` / `verify-fast`，重型真机 `verify-instances` / `verify-all` 默认经 [ci-route](.dev-tools/cmd/ci-route/README.md) 走云端 CI，离线用 `*-local` 兜底）。

## 完整总目录

### 一、核心组件、配置与专题（[文档总索引](docs/README.md)）

| 章节 | 干嘛的 | 什么时候翻阅 |
| --- | --- | --- |
| [开发、构建与测试](docs/development.md) | Go 多模块 `GOWORK=off` 独立构建校验、属性/模糊测试、`eucli-run` 动作与云端 CI 流 | 初次接手、本地开发、跑验证或提 PR 时 |
| [服务端 (`server/`)](server/README.md) | `eucli-deep-wiki-server` 启动参数、服务画像（`service-profile.json`）、容器与平台托管边界 | 部署、配置或维护服务端时 |
| [命令行 (`cli/`)](cli/README.md) | `eucli-dw` 连接配置优先级、边界约束、流分离约定与独立构建 | 安装、配置或维护命令行客户端时 |
| [契约守护者 (`guard/`)](guard/README.md) | 独立于两侧的可执行契约定义与全链路端到端验证 | 核对 HTTP 接口、错误码、退出码或跑契约门禁时 |
| [仓内工具 (`tools/`)](tools/README.md) | `tools/pack`（原始发布包制作）与 `tools/version`（版本一致性校验） | 制作发版原始包或检查版本号一致性时 |
| [启动配置 (`launch/`)](launch/README.md) | 同机多实例隔离标识、数据目录与监听端口配置及优先级规则 | 本机多分支并行调试服务端时 |

### 二、本地预览、造数、编排与共享底座（[开发工具区](.dev-tools/README.md)）

| 工具 | 干嘛的 | 什么时候翻阅 |
| --- | --- | --- |
| [dev-preview](.dev-tools/dev-preview/README.md) | 独立隔离预览启动器：自动编译、按预设灌数、完成健康与鉴权探活并输出就绪 JSON | 一键拉起零污染隔离服务端预览或联调时 |
| [eucli-testdata](.dev-tools/eucli-testdata/README.md) | 外部目录测试数据生成器：必备基底、4 颗主题原子、3 套场景预设与固定种子复现 | 为实例验收、排障或规模演练铺设数据时 |
| [common](.dev-tools/common/README.md) | 零外部依赖共享底座：`localinst`、`gitserve`、`testdataspec` 与测试底座 `toolutil`/`actionrunner`/`ciroute`/`sandbox` | 维护或新增隔离验证与开发工具时 |
| [run-actions](.dev-tools/cmd/run-actions/README.md) | 跨平台纯 Go 动作执行器：读取 `eucli-run.json` 顺序或有界并行编排并防循环调用 | 维护组合验证入口或排查动作调度时 |
| [ci-route](.dev-tools/cmd/ci-route/README.md) | 重型验证默认云端 CI 路由器（自动接管/触发云端，保留 `*-local` 本机兜底） | 理解或排查 `verify-all` / `verify-instances` 路由行为时 |

### 三、自动化验证工具（[长期验证工具](.dev-tools/general-verification-tools/README.md)）

| 验证原子 | 干嘛的 | 覆盖边界 |
| --- | --- | --- |
| [verify-static-lint](.dev-tools/general-verification-tools/verify-static-lint/README.md) | 多模块统一静态检查 | 6 个 Go 模块的 `gofmt`、模块级 `.golangci.yml`、`go vet` 与 `GOWORK=off` 双侧独立编译硬校验 |
| [verify-secret-scan](.dev-tools/general-verification-tools/verify-secret-scan/README.md) | 静态密钥扫描 | 工作区、暂存区与全量历史 `gitleaks` 扫描（`--redact` 脱敏） |
| [verify-doc-check](.dev-tools/general-verification-tools/verify-doc-check/README.md) | 静态文档体检 | 死链、野文档、根 `README.md` 一跳直达硬门禁、边界纪律与 Git 依赖锚点（`edm --strict`） |
| [verify-ssot](.dev-tools/cmd/verify-ssot/README.md) | 单一事实源基线 | 跨清单版本一致性基线与五类单一事实源按仓核查指引 |
| [verify-lint-baseline](.dev-tools/cmd/verify-lint-baseline/README.md) | 多栈 Lint 配置基线 | 递归扫描多栈严格 Lint 配置基线（`LINT-09/10/11`）与扩展核查指引 |
| [verify-timeout-baseline](.dev-tools/cmd/verify-timeout-baseline/README.md) | 硬编码超时反模式基线 | 全仓非测试源码硬编码超时字面量拦截（`AP-01`）与活性管理核查指引 |
| [verify-test-system](.dev-tools/cmd/verify-test-system/README.md) | 测试体系元自检 | 导入隔离、原子自测、配置与模板印记（`TPL-01`）、CI 防重触发（`CI-01/02`）、单文件行数上限（`SIZE-01`）与文档洁净度 |
| [verify-isolation](.dev-tools/general-verification-tools/verify-isolation/README.md) | 完整隔离自检器（真机） | 同机双实例并发隔离、端口冲突拒绝、参数优先级、哨兵零越界与停机清零 |
| [verify-inst-server](.dev-tools/general-verification-tools/verify-inst-server/README.md) | 隔离实例端到端验收（真机） | 零依赖拉起真实服务端并用真实 `eucli-dw` 完成冷启动、鉴权与业务全链路核验 |
| [verify-testdata](.dev-tools/general-verification-tools/verify-testdata/README.md) | 测试数据全生命周期验收（真机） | 生成器确定性、防重追加、安全重置、隔离服务端承接与异常样本反证 |
| [verify-repro-build](.dev-tools/cmd/verify-repro-build/README.md) | 可复现构建验收 | 双独立临时目录与独立编译缓存下校验 `server` 与 `cli` 产物逐字节 SHA-256 一致与零污染 |
| [verify-benchmark](.dev-tools/cmd/verify-benchmark/README.md) | 性能基准验收 | 预热加多轮采样的中位数/P95 绝对阈值与基线 JSON 回归退化双重门禁 |

### 四、按仓定制占位入口（运行即提示补全或删除）

| 占位入口 | 对应场景 | 处理方式 |
| --- | --- | --- |
| [verify-data-migration](.dev-tools/cmd/verify-data-migration/README.md) | 本地持久化配置/索引/状态跨版本演进与损坏恢复 | 运行查看指引；落地实测后摘除占位 |
| [verify-subprocess-safety](.dev-tools/cmd/verify-subprocess-safety/README.md) | 业务派生 `git` 子进程的限流、输出截断与进程树清理 | 运行查看指引；落地实测后摘除占位 |
| [verify-security-policy](.dev-tools/cmd/verify-security-policy/README.md) | 路径穿越、远端地址与权限过滤统一安全策略判定 | 运行查看指引；落地实测后摘除占位 |
| [verify-build-cache](.dev-tools/cmd/verify-build-cache/README.md) | 日常 CI 与发版工作流的 Go 构建缓存配置与同仓互通 | 运行查看指引；落地核验后摘除占位 |
| [verify-path-centralization](.dev-tools/cmd/verify-path-centralization/README.md) | 配置、数据、缓存与状态文件路径函数化归口（去硬拼接） | 运行查看指引；落地门禁后摘除占位 |

## 发布（Release）

- **服务端商店应用（默认云端发布）**：手动触发 [`.github/workflows/release-app.yml`](.github/workflows/release-app.yml)（调用 `eucli-projects/fast-window-release-workflows/.github/workflows/release-fw-app.yml@main`），发布至本仓 GitHub Releases 并自动更新 `eucli-projects/fast-window-plugins-download`：

  ```bash
  gh workflow run release-app.yml -f dry_run=true   # 预演（不上传、不写远端索引）
  gh workflow run release-app.yml                   # 正式发布
  ```

- **`eucli-dw` 命令行客户端（默认云端发布）**：手动触发 [`.github/workflows/release-cli.yml`](.github/workflows/release-cli.yml)（调用 `eucli-projects/eucli-cli-release-workflows/.github/workflows/release-cli.yml@main`），交叉构建三平台二进制发布至本仓 GitHub Releases 并自动更新 `eucli-projects/eucli-cli-release`：

  ```bash
  gh workflow run release-cli.yml -f dry_run=true   # 预演（不上传、不写远端索引）
  gh workflow run release-cli.yml                   # 正式发布
  ```

- **可选本地发布**：显式要求本地执行时分别复用对应领域发布仓 CLI 并通过 `--core <release-workflows>` 指向通用内核（`node <fast-window-release-workflows>/bin/fw-release.mjs app ...` / `node <eucli-cli-release-workflows>/bin/cli-release.mjs ...`）。

<!-- edm-dep: eucli-run.json @ e33274a3f24d -->
