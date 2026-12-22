> 归属：[长期验证工具](../README.md)

# verify-inst-server：隔离实例端到端验证

无需外部租约服务，直接通过仓内自隔离参数拉起真实服务端，再用真实命令行完成一次纯网络黑盒验收：
冷启动、鉴权门禁、业务全链路、停机与零污染。全程不接触宿主机正式数据目录、用户主目录与固定端口。

## 前置条件

- `git` 与 `go` 在 PATH 中（本机与云端双平台 CI 直接可跑）。

## 怎么跑

```bash
go -C .dev-tools run ./general-verification-tools/verify-inst-server -root ..
```

参数：

| 参数 | 作用 | 不写时 |
| --- | --- | --- |
| `-root` | 仓库根目录 | `.` |

`eucli-run.json` 登记为 `atom-inst-server`，已纳入 `verify-instances` 薄封装并接入双平台 CI。

## 验收内容

1. **隔离编译**：在系统临时目录内用 `GOWORK=off` 分别编译服务端与命令行，同时复证双侧独立构建。
2. **本地参考仓库**：临时铺一份带多文件与检索关键字的真实 Git 仓库，以自签名 TLS 的 smart HTTP 只读提供，不依赖外网仓库服务。
3. **冷启动与画像**：服务端在隔离 `-data-dir` 就绪并输出 `is ready` 与实例标识；`service-profile.json` 的端口等于分配端口，口令不进入日志与公开探活接口。
4. **鉴权门禁**：无钥匙与错钥匙请求均非零退出；无钥匙直连受保护接口返回 401。
5. **纯网络全链路**：`repo add`、`sync`、`repos`、`tree`、`search`、`get`、`reload`、`status` 全部经真实 `eucli-dw` 完成。
6. **停机与零污染**：停机后断言隔离端口关闭、哨兵用户主目录为空、仓库默认 `data/` 与源码树 `git status` 前后一致。
