> 归属：[开发工具区](../README.md)

# common：开发与验证工具共享底座

本目录存放 `eucli-deep-wiki` 开发与验证工具共用的零外部依赖 Go 共享包（属于独立模块 `devtools`，产品模块 `server/` 与 `cli/` 禁止导入）。

## 共享包概览

| 包 | 职责说明 |
| --- | --- |
| `localinst/` | 零外部依赖仓内自隔离实例底座：在 `GOWORK=off` 下独立编译双端、预占空闲回环端口、生成默认隔离配置、构造含哨兵主目录与本地 CA 的子进程环境、托管服务端启停与 `/healthz` 就绪等待，并提供 Git 工作区与受保护目录的零污染快照比对 |
| `gitserve/` | 本机回环自签名 TLS 只读 Git smart HTTP 服务：自动签发临时 CA（`git-ca.pem`）与 `127.0.0.1` 服务证书，将裸仓库目录只读暴露给验证实例作为远端地址 |
| `testdataspec/` | `eucli-testdata` 生成器与 `verify-testdata` 验收原子共用的稳定契约常量：目录与文件名、标记文件结构、4 颗主题原子与 3 套预设名、多语言检索目标与冻结异常样本命名 |

## 自测

```powershell
go -C .dev-tools test ./common/...
```

<!-- edm-dep: .dev-tools/common/testdataspec/testdataspec.go @ d0c60f9284c6 -->
