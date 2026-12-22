> 归属：[长期验证工具](../README.md)

# verify-isolation：完整隔离自检器

无需外部租约服务，直接编译真实 `eucli-deep-wiki-server` 与 `eucli-dw`，在同机同时拉起多份隔离实例，自动校验仓库的实例隔离能力是否完整且无退化。本机与云端双平台 CI 共用同一入口。

## 怎么跑

```bash
go -C .dev-tools run ./general-verification-tools/verify-isolation -root ..
```

`eucli-run.json` 登记为 `atom-verify-isolation`，已纳入 `verify-instances` 与 `verify-all` 薄封装，并直接接入 GitHub Actions 双平台 CI。

## 校验的 4 条硬事实

1. **同机双实例并发不打架**：以 `-data-dir`、`-instance`、`-http-address 127.0.0.1:0` 同时拉起 `iso-alpha` 与 `iso-beta`，校验动态端口不同、画像口令独立；向 `alpha` 写入并同步仓库后，`beta` 仓库数仍为 `0`，且 `alpha` 口令访问 `beta` 返回 `401`。
2. **端口冲突显式拒绝**：向已被占用的端口重复启动实例，校验进程非零退出且绝不输出 `is ready`。
3. **参数覆盖与优先级真实生效**：校验环境变量 `EUCLI_DW_DATA_DIR` / `EUCLI_DW_INSTANCE` / `EUCLI_DW_HTTP_ADDRESS` 独立生效，且命令行参数严格优先于环境变量。
4. **零越界与停机清零**：停机后断言所有监听端口完全关闭，所有隔离哨兵主目录（`HOME` / `XDG_*` / `APPDATA`）仍为空目录，仓库默认 `data/` 与源码树 `git status` 零改动。
