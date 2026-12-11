> 归属：[长期验证工具](../README.md)

# verify-inst-server：隔离实例端到端验证

把真实服务端交给本机 `eucli-inst` 托管，再用真实命令行完成一次纯网络黑盒验收：
冷启动、鉴权门禁、业务全链路、停机与零污染。全程不接触宿主机正式数据目录与端口。

## 前置条件

- 本机 `eucli-inst-server` 已由操作者或 FastWindow 启动（本工具不会拉起服务端）。
- `git` 与 `go` 在 PATH 中；`eucli-inst` 可通过参数、环境变量或 PATH 找到。

## 怎么跑

```powershell
go -C .dev-tools run ./general-verification-tools/verify-inst-server -root ..
```

参数：

| 参数 | 作用 | 不写时 |
| --- | --- | --- |
| `-root` | 仓库根目录 | `.` |
| `-inst-bin` | `eucli-inst` 可执行文件 | 依次回退到 `EUCLI_INST_BIN` 与 PATH |

`eucli-run.json` 登记为 `atom-inst-server`，可由 `verify-instances` 薄封装单独调度。

## 验收内容

1. **隔离编译**：在系统临时目录内用 `GOWORK=off` 分别编译服务端与命令行，
   同时复证双侧独立构建。
2. **本地参考仓库**：临时铺一份带多文件与检索关键字的真实 Git 仓库，
   以自签名 TLS 的 smart HTTP 只读提供，不依赖外网仓库服务。
3. **冷启动与画像**：服务端在租约 `dataDir` 就绪并输出 `is ready`；
   `service-profile.json` 的端口等于租约端口，口令不进入日志与公开探活接口。
4. **鉴权门禁**：无钥匙与错钥匙请求均非零退出；无钥匙直连受保护接口返回 401。
5. **纯网络全链路**：`repo add`、`sync`、`repos`、`tree`、`search`、`get`、
   `reload`、`status` 全部经真实 `eucli-dw` 完成。
6. **停机与零污染**：经 `eucli-inst down --purge-evidence` 停机；断言隔离端口关闭、
   无残留活跃租约、源码树 `git status` 前后一致。

## 退出与产物

- 全部通过退出码为 `0`；任一断言失败返回非零并打印失败阶段与命令输出。
- 编译产物、参考仓库与命令行配置全部位于系统临时目录，结束时整体删除。
- 临时租约带 900 秒上限；验证异常中断时也不会长期占住端口与目录。
- 进程日志位于租约 `logs` 目录，停机时由 `eucli-inst` 复制进证据区；
  本工具在停机时显式清理证据，不向宿主机正式数据目录留下记录。
