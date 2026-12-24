# Eucli Deep Wiki

集中托管本地「只读参考代码库」的服务端与独立命令行套件（Go 多模块工作区，Fast Window v5 `service-app`）。

**职责与核心边界**
- **两个互不相干的程序**：`eucli-deep-wiki-server`（长期运行服务端，负责同步参考仓并提供 HTTP 内容/管理接口）与 `eucli-dw`（临时执行的命令行客户端，通过网络查询与管理）。
- **零共享代码**：`server/` 与 `cli/` 是完全独立的 Go 模块，互不引用、各自独立构建，唯一公共约定由外部契约守护者 `guard/` 校验。
- **单向网络隔离**：`eucli-dw` 只认服务端地址与 API Key，绝不接触服务端本机文件或配置；发版事务由 GitHub Actions 云端发布工作流（分别调用 `eucli-projects/fast-window-release-workflows` 与 `eucli-projects/eucli-cli-release-workflows`）负责。

## 导航

| 文档 | 干嘛的 | 什么时候必读 |
| --- | --- | --- |
| [服务端 (`server/`)](server/README.md) | 服务端启动参数、服务画像（`service-profile.json`）、容器与平台托管边界 | 部署、配置或维护 `eucli-deep-wiki-server` 时 |
| [命令行 (`cli/`)](cli/README.md) | `eucli-dw` 连接配置优先级、边界约束、输出约定与构建 | 安装、配置或维护 `eucli-dw` 时 |
| [契约守护者 (`guard/`)](guard/README.md) | 独立于两侧的可执行契约定义与全链路端到端验证 | 核对 HTTP 接口、错误码、退出码或跑契约门禁时 |
| [文档总索引 (`docs/`)](docs/README.md) | 本地开发、`GOWORK=off` 独立构建校验与全量测试入口 | 准备开发、打包或运行全部测试时 |
| [仓内工具 (`tools/`)](tools/README.md) | `tools/pack`（打包）与 `tools/version`（版本校验）使用说明 | 制作发版原始包或检查版本号一致性时 |
| [启动配置 (`launch/`)](launch/README.md) | 同机多实例隔离标识、数据目录与监听端口配置 | 本机多分支并行调试服务端时 |
| [开发工具 (`.dev-tools/`)](.dev-tools/README.md) | 仓内分支适配器配置说明 | 调整开分支自动生成规则时 |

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
