> 归属：[仓库总入口](../README.md)

# launch：启动配置

让同一个服务端在一台机器上同时跑多份、互不干扰。

## 文件

- `launch.example.json`：示例，进 git。花括号里的是占位，开分支时由 eucli-cf 替换成这个分支的值。
- `launch.local.json`：真正生效的那份，不进 git。开分支时自动生成；手工使用时把示例复制过来，把占位换成实际的值。

## 配置项

| 项 | 作用 | 不写时 |
|---|---|---|
| `instance` | 实例名，记录在启动日志中用于区分实例 | 无 |
| `dataDir` | 数据根目录（绝对路径），其下放服务画像、仓库、索引、缓存与同步状态 | 按配置文件的 `dataRoot` 解析（相对路径按程序本体实例根解析；容器等外部绝对配置场景按配置文件所在目录解析） |
| `port` | HTTP 监听端口（`1..=65535`）；填写时同步写入本实例数据目录的 `service-profile.json` | 不改服务画像，沿用已有画像或默认值 `9997` |

三项都可省略；整个文件不存在时，服务按默认方式启动，且绝不改动已有的 `service-profile.json`。

## 生效路径

- 服务端启动时只读可执行文件旁边的 `launch.local.json`，与从哪个工作目录启动无关。
- 命令行 `-http-address` 仍保留最高优先级（仅对当次运行生效）。
- 正式发版打包（`tools/pack`）只包含编译后的可执行文件与打包配置，绝不包含 `launch.local.json`。

## 隔离实例接入（eucli-inst）

- `eucli-inst.toml`：交给本机 `eucli-inst` 的声明式接入清单。声明 `api` 端口与
  `data`/`temp`/`logs`/`evidence` 隔离目录，托管单个服务端进程，就绪条件是日志命中
  `is ready`；`[protect]` 要求 `data` 与 Git 工作区在运行前后保持不变。
- `eucli-inst-config.tpl.json`：渲染进租约根目录的服务端配置模板。数据根写相对名字
  `data`，按配置文件所在目录解析到租约数据目录，因此模板本身不含任何绝对路径。
- 调用方通过 `--var server_exe=<编译产物>` 与 `--var git_ca=<本地 CA>` 注入运行期事实；
  `GIT_SSL_CAINFO` 与环境变量只在受托管进程内生效。
- 用法示例见 [verify-inst-server](../.dev-tools/general-verification-tools/verify-inst-server/README.md)。

<!-- edm-dep: launch/launch.example.json @ bfd8ee8e79f4 -->
