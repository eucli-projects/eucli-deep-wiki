> 归属：[开发工具区](../README.md)

# common：开发与验证工具共享底座

本目录存放 `eucli-deep-wiki` 开发与验证工具共用的零外部依赖 Go 共享包（属于独立模块 `devtools`，产品模块 `server/` 与 `cli/` 禁止导入）。

## 共享包概览

| 包 | 职责说明 |
| --- | --- |
| `localinst/` | 本仓业务隔离实例底座：在 `GOWORK=off` 下独立编译双端、预占空闲回环端口、生成默认隔离配置、构造含哨兵主目录与本地 CA 的子进程环境、托管服务端启停与 `/healthz` 就绪等待，并提供 Git 工作区与受保护目录的零污染快照比对 |
| `gitserve/` | 本机回环自签名 TLS 只读 Git smart HTTP 服务：自动签发临时 CA（`git-ca.pem`）与 `127.0.0.1` 服务证书，将裸仓库目录只读暴露给验证实例作为远端地址 |
| `testdataspec/` | `eucli-testdata` 生成器与 `verify-testdata` 验收原子共用的稳定契约常量：目录与文件名、标记文件结构、4 颗主题原子与 3 套预设名、多语言检索目标与冻结异常样本命名 |
| `toolutil/` | `CLI > ENV > PATH` 外部工具定位、跨平台规范路径与重解析点校验、原子落盘、流式 SHA-256、结构化诊断与排序、源码扫描辅助、占位入口执行器与通用基线模板提示原语 |
| `actionrunner/` | `eucli-run.json` 解析、调用栈防环与深度上限守卫、跨平台命令执行与进程树取消联动 |
| `ciroute/` | 可注入测试的云端 CI 路由器（防递归守卫、脏工作区/游离 HEAD/远端 SHA 核验、历史结果复用、防重触发与低频轮询） |
| `sandbox/` | 通用隔离会话、按环境变量拆分哨兵目录、同时多端口预占与占坑、跨平台整棵进程树终止（含孙进程回收）、受控输出截断/限流、活动看门狗超时与预热多轮中位数/P95 基线回归性能辅助 |

## 自测

```powershell
go -C .dev-tools test -count=1 ./common/...
```

<!-- edm-dep: .dev-tools/common/testdataspec/testdataspec.go @ d0c60f9284c6 -->
