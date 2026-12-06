> 归属：[仓库总入口](../README.md)

# eucli-dw（命令行客户端）

面向任意终端的参考仓库查阅与管理 CLI（独立 Go 模块 `cli/`，与 `server/` 零共享代码）。

**边界约束**
- 只通过 HTTP 与服务端通信，**绝不读取服务端配置文件、不猜测部署目录、不触碰服务端本机文件**；本地只写自己的连接配置与用户显式指定的下载产物。
- 每次调用临时执行、跑完即退，不缓存仓库内容。

## 连接配置

只需提供服务端地址（`server`）与服务端画像中的接口口令（`apiKey`）。配置文件解析优先级：

1. `--config <路径>`
2. 环境变量 `EUCLI_DW_CONFIG`（可指向目录）
3. 平台默认配置路径

## 命令入口与输出约定

- 完整命令清单、多路径语法、默认排除规则与参数选项以内置帮助 `eucli-dw --help` 及 `eucli-dw <子命令> --help` 为准；与服务端的映射与退出码契约以 [guard/README.md](../guard/README.md)（`guard/contract/`）为唯一事实源。
- **流分离约定**：`stdout` 只输出业务数据；截断提示、页码/跳过说明与错误信息一律写 `stderr`。

## 独立构建与测试

```powershell
go -C cli build -o eucli-dw.exe ./cmd/eucli-dw
cd cli && $env:GOWORK='off'; go build ./... && go test ./...
```

<!-- edm-dep: cli/cmd/eucli-dw/main.go @ 9941fbb72329 -->
