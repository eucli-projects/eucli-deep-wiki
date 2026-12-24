> 归属：[开发工具区](../README.md)

# dev-preview：独立隔离预览启动器

为 `eucli-deep-wiki` 一键拉起零污染的独立隔离服务端预览实例：创建独立临时工作区、在 `GOWORK=off` 下编译当前源码 `eucli-deep-wiki-server`（或复用 `--exe`）、按预设调用 `eucli-testdata` 灌入受控测试数据（或以 `none` 初始化空库）、完成 `/healthz` 与 `/status` 鉴权探活后向标准输出打印单行紧凑 JSON，收到停机信号时优雅回收进程与临时目录。

## 运行方式

```powershell
# 零参数一键启动（默认使用 showcase 预设与动态空闲回环端口）
go -C .dev-tools run ./dev-preview -root ..

# 或通过仓根动作清单直接触发
eucli-run run eucli-deep-wiki dev-preview
```

## 常用参数

| 参数 | 说明 | 默认值 |
| --- | --- | --- |
| `--root <dir>` | `eucli-deep-wiki` 仓库根目录（校验存在 `fw-app.json`、`go.work`、`server/go.mod`） | `.` |
| `--preset <name>` | 测试数据预设：`minimal`、`showcase`、`stress`、`none`（空库） | `showcase` |
| `--instance <id>` | 显式实例标识（须以字母或数字开头） | 自动生成（`preview-<8hex>`） |
| `--data-dir <absPath>` | 显式隔离根目录（显式传入时退出永不自动删除） | 自动创建临时目录 |
| `--keep-data` | 退出时保留自动创建的临时预览目录 | `false` |
| `--port <0\|1024-65535>` | HTTP 监听端口（`0` 表示自动分配空闲回环端口） | `0` |
| `--no-build` | 跳过编译，配合 `--exe` 复用已编译二进制 | `false` |
| `--exe <absPath>` | 已编译的 `eucli-deep-wiki-server` 可执行文件路径 | 空 |
| `--ready-file <absPath>` | 原子写入就绪状态 JSON 的文件路径 | 空 |
| `--stop-on-stdin-eof` | 监听 stdin 的 EOF 或 `stop` 行触发优雅停机 | `false` |

## 就绪状态与生命周期

- 服务通过 `GET /healthz` 与携带 `Authorization: Bearer <apiKey>` 的 `GET /status` 探活后，向 `stdout` 输出单行紧凑 JSON（字段：`app`、`branch`、`instance`、`pid`、`dataDir`、`url`、`port`、`apiKey`、`preset`）；
- 收到 `SIGINT` / `SIGTERM`（或 `--stop-on-stdin-eof` 触发）时在 10 秒宽限期内优雅停机，并仅在自动创建临时目录且未指定 `--keep-data` 时回收临时工作区；
- 退出码：`0` 正常结束（含 `-h`/`--help`），`1` 运行失败，`2` 参数错误。

<!-- edm-dep: .dev-tools/dev-preview/options.go @ e32b8291435d -->
<!-- edm-dep: .dev-tools/dev-preview/status.go @ e32b8291435d -->
