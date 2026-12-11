> 归属：[general-verification-tools](../README.md)

# verify-secret-scan：静态密钥扫描原子

基于 `gitleaks`（v8+）扫描当前工作区（含未跟踪文件）、暂存区与全量提交历史，统一使用仓库根 `.gitleaks.toml`（继承官方默认规则，仅排除非源码产物）。

## 定位与禁区

- 只读扫描：不改写源码、不执行仓库代码、不联网。
- 不替代凭据轮换：发现真实泄露仍须立即吊销并清理历史；白名单只留给经人工核实的合成占位串。
- 构建产物与依赖缓存不进入扫描；测试目录与源码始终保留在扫描范围内。

## 核心调用方式

```powershell
# 全量：工作区 → 暂存区 → 全量历史
go -C .dev-tools run ./general-verification-tools/verify-secret-scan -root ..

# 只扫工作区（日常快检）
go -C .dev-tools run ./general-verification-tools/verify-secret-scan -root .. -mode dir
```

- `-root`：仓库根目录，需含 `fw-app.json`、`go.work` 与显式声明 `useDefault = true` 的 `.gitleaks.toml`。
- `-gitleaks-bin`：显式指定可执行文件；缺省依次读取 `GITLEAKS_BIN` 与 PATH。
- `-mode`：`all`（默认）、`dir`、`staged` 或 `git`。

所有模式强制携带仓内配置、去横幅与脱敏输出；`git` 模式固定扫描 `--all` 历史。全部通过时退出码为 `0`，任一失败以非零码退出。

## 读写范围与产物落点

- 只读仓库与 Git 历史，不向仓库写入文件；扫描临时样本只在系统临时目录中进行。
- 命中内容经 `--redact` 脱敏后输出，终端与构建日志不会出现完整明文。

## 构建与自测

```powershell
go -C .dev-tools test ./general-verification-tools/verify-secret-scan
```

单元测试覆盖参数解析、根目录与 `.gitleaks.toml` 校验、各模式命令拼装，以及隔离临时目录中的合成陷阱凭据负向反证（断言非零退出、命中 `github-pat` 规则且输出不含明文）。
