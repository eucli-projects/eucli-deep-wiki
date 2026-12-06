> 归属：[仓库总入口](../README.md)

# eucli-deep-wiki-server（服务端）

长期运行的参考仓库托管服务（独立 Go 模块 `server/`，不依赖 `cli/` 或 `guard/`），负责定时同步只读参考仓库并对外暴露 HTTP 内容与管理接口。

## 启动与运行形态

服务端没有子命令，只接受启动参数（`-config`、`-http-address`、`-once`）：

```powershell
go -C server build -o eucli-deep-wiki-server.exe ./cmd/eucli-deep-wiki-server
./eucli-deep-wiki-server.exe -config configs/config.json
./eucli-deep-wiki-server.exe -config configs/config.json -once   # 仅同步一轮后退出
```

支持三种部署形态（同一二进制、同一套配置字段与接口契约）：
- **独立部署 / Windows 脚本**：运行数据与配置位于源码仓之外（样例见 `configs/config.json.example`、`scripts/windows/`）。
- **容器部署**：基于根目录 `Dockerfile` 与 `docker-compose.yml`，配置只读挂载、数据目录读写挂载，缺失配置直接失败。
- **Fast Window 平台托管（`service-app`）**：由根目录 `fw-app.json` 声明启动参数与就绪检测；常驻模式就绪后打印固定口径日志行（含 `is ready`）。

## 服务画像与配置边界

- **服务画像（`<dataRoot>/service-profile.json`）**：首次启动自动生成 `{port, key}` 并落盘。运行期长期端口与接口口令均以画像为准；`config.json` 中的 `httpAddress` 与 `apiKeys` 仅作首次生成初值（`apiKeys` 省略时自动生成 64 位随机口令，填写但非法时启动失败）。
- **端口优先级**：命令行 `-http-address`（仅本次生效、不写回画像） > `service-profile.json` > 首次生成时的 `config.json`（多实例调试覆盖见 [launch/README.md](../launch/README.md)）。
- **参考仓只读语义**：同步时会清理参考仓内本地改动与未登记残留，严禁把参考仓当作开发副本使用。
- **接口与错误契约**：全部 HTTP 路由、字段、错误标识与状态码以可执行契约 [guard/README.md](../guard/README.md)（`guard/contract/`）为唯一事实源。

## 独立构建与测试

```powershell
# 验证服务端零耦合独立编译（不依赖 go.work / cli / guard）
cd server && $env:GOWORK='off'; go build ./... && go test ./...
```

<!-- edm-dep: fw-app.json @ f1f216d17505 -->
<!-- edm-dep: configs/config.json.example @ dac9f6082266 -->
<!-- edm-dep: Dockerfile @ 2f1494e4b2d0 -->
