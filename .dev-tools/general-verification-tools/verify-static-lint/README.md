> 归属：[general-verification-tools](../README.md)

# verify-static-lint：多模块静态检查原子

逐个模块执行 `gofmt`、`golangci-lint`（各模块自带版本化 `.golangci.yml` v2）与 `go vet`，并在显式 `GOWORK=off` 下分别独立编译 `server/` 与 `cli/`，把宪章的双侧零共享与工具隔离固化为可执行门禁。

## 定位与禁区

- 只做静态检查：不启动服务端、不发起网络请求、不改写源码。
- 不替代契约测试与单元测试；运行期行为由 `guard/` 与各模块测试负责。
- 不自动修复告警，也不在工具内维护额外白名单；各模块规则以各自目录的 `.golangci.yml` 为准。

## 核心调用方式

```powershell
go -C .dev-tools run ./general-verification-tools/verify-static-lint -root ..
```

- `-root`：仓库根目录，需含 `fw-app.json`、`go.work` 与全部模块的 `go.mod` / `.golangci.yml`。
- `-golangci-lint-bin`：显式指定可执行文件；缺省依次读取 `GOLANGCI_LINT_BIN` 与 PATH。

检查范围固定为 `server`、`cli`、`guard`、`tools/pack`、`tools/version`、`.dev-tools` 六个模块；新增模块须在工具内登记。

## 读写范围与产物落点

- 只读源码与配置，不向仓库写入任何文件；`golangci-lint` 缓存由其自身管理。
- 逐步骤原样透传输出；任一步失败立即以非零退出码结束。

## 构建与自测

```powershell
go -C .dev-tools test ./general-verification-tools/verify-static-lint
```

单元测试覆盖参数解析、非法根目录拦截、全部模块的步骤编排、`GOWORK=off` 环境隔离，以及用真实 `server/.golangci.yml` 扫描临时违规模块的 `depguard` 负向反证。
