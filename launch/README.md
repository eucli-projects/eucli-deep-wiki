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

## 生效路径与参数优先级

- 服务端运行期隔离参数严格按以下优先级生效：**命令行参数 > 环境变量 > 程序本体旁 `launch.local.json` > 配置文件 / 默认值**。
  - `-data-dir` / `EUCLI_DW_DATA_DIR`：覆盖数据根目录（必须是绝对路径），所有画像、仓库、索引、缓存与同步状态全部收口于此，不污染源码树或宿主机默认用户目录。
  - `-instance` / `EUCLI_DW_INSTANCE`：覆盖实例标识，记录在启动日志（`launch instance: <name>`）中便于多开区分。
  - `-http-address` / `EUCLI_DW_HTTP_ADDRESS`：覆盖当次监听地址（不写回 `service-profile.json`），支持 `127.0.0.1:0` 由操作系统原子分配空闲端口并在 `is ready` 日志行输出实际监听地址。
- 正式发版打包（`tools/pack`）只包含编译后的可执行文件与打包配置，绝不包含 `launch.local.json`。

## 多实例自隔离与自动化自检

本仓库不依赖外部租约中控，手动调试或 AI 排障时直接传参即可同机并行拉起任意多份完全隔离的服务端：

```bash
./eucli-deep-wiki-server -config configs/config.json -data-dir /tmp/dw-a -instance dev-a -http-address 127.0.0.1:0
./eucli-deep-wiki-server -config configs/config.json -data-dir /tmp/dw-b -instance dev-b -http-address 127.0.0.1:0
```

隔离完整性由仓内自检器 [verify-isolation](../.dev-tools/general-verification-tools/verify-isolation/README.md) 与端到端验收 [verify-inst-server](../.dev-tools/general-verification-tools/verify-inst-server/README.md) 持续把关（本机与云端双平台 CI 均自动执行）。

<!-- edm-dep: launch/launch.example.json @ bfd8ee8e79f4 -->
