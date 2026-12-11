> 归属：[开发工具区](../README.md)

# eucli-testdata：外部目录测试数据生成器

按中央《测试数据生成器范式》落地：测试数据即代码，随源码共版本演进；源码仓只提交
生成器，不提交任何成品静态数据目录。必备基底、主题原子与场景预设三层同构，固定种子
可精确复现，目标目录只由 `-out` 显式注入。

## 定位与禁区

- 只向显式 `-out` 目录写盘；空路径、磁盘根、系统目录与本应用源码树内部一律立即报错，
  绝不静默回退到任何默认目录。
- 不向源码树、当前工作目录写盘，也不在仓库内留下任何生成产物。
- 只依赖 Go 标准库与本地 `git` 命令行；生成过程不联网，也不读取实时时钟参与内容。
- 接口钥匙由种子确定性派生，源码与文档不出现任何凭据字面量。

## 三层结构

### 必备基底（每次全新铺底必产）

- `config.json`：合法的服务端配置，`dataRoot` 指向同目录下的 `data/`；
- `data/service-profile.json`：64 位小写十六进制钥匙与固定隔离端口；
- `data/repositories.json`：空仓库清单；`data/repository/`：仓库落盘根目录；
- `client-config.json`：与服务画像配套的命令行参考配置骨架；
- `.eucli-testdata.json`：生成器目录标记，只有带它的目录才允许 `-reset`。

### 主题原子（全部独立可直调）

| 主题 | 内容 |
| --- | --- |
| `basic-repo` | 最小合法本地参考 Git 仓库：README、标准 Go 文件、两次固定提交 |
| `multi-lang-repo` | 固化多语言样本仓库：Go、Rust、TypeScript、Markdown、中文文件名、含空格路径、多行代码块与特殊符号检索目标、二进制占位文件 |
| `bulk-random` | 按固定种子生成的多仓多文件确定性随机仓库集合，`-count` 控制仓库数量 |
| `corrupt-config` | 冻结的异常配置与服务画像样本：非法端口、截断 JSON、空白钥匙，供拒绝启动演练 |

### 场景预设（上层自由叠层）

| 预设 | 组合 |
| --- | --- |
| `minimal` | 必备基底 + `basic-repo` |
| `showcase` | 必备基底 + `basic-repo` + `multi-lang-repo` + `corrupt-config` |
| `stress` | 必备基底 + `bulk-random` |

预设与显式 `-topic` 取并集，去重后按固定顺序生成；只给 `-topic` 时不套用默认预设。

## 三种生成模式合一

- **高质量固化用例**：`multi-lang-repo` 与 `corrupt-config` 是长期复利的定向样本。
- **受控随机**：`bulk-random` 由 `-seed` 与 `-count` 确定规模与内容，同参数完全复现。
- **参数化手调**：预设、主题、种子、数量与生命周期动作全部由命令行显式指定。

## 生命周期契约

- **全新铺底**：目标不存在或为空目录时生成完整基底与所选主题；非空且无标记的目录拒绝写入。
- **防重增量追加**（`-append`）：只允许带标记的已有生成器目录；新主题或新批次使用
  `<主题>-2`、`<主题>-3` 一类确定性后缀，既有文件与提交历史零改写。
- **安全重置**（`-reset`）：只允许带标记的目录；先清空再按本次参数重建，陌生非空目录绝不触碰。
- **确定性**：固定 Git 身份与提交时间，所有内容由种子派生；同参数同种子连续生成两份，
  文件内容与提交历史等价。

## 怎么跑

```powershell
# 查看能力清单
go -C .dev-tools run ./eucli-testdata list
go -C .dev-tools run ./eucli-testdata list -json

# 一站式验收场景包
go -C .dev-tools run ./eucli-testdata generate -out <外部目录> -preset showcase -seed 20261211

# 叠加主题与多批随机仓库
go -C .dev-tools run ./eucli-testdata generate -out <外部目录> -topic multi-lang-repo -append
go -C .dev-tools run ./eucli-testdata generate -out <外部目录> -topic bulk-random -count 5 -append

# 安全重建
go -C .dev-tools run ./eucli-testdata generate -out <外部目录> -reset -preset minimal
```

参数：

| 参数 | 作用 | 不写时 |
| --- | --- | --- |
| `-out` | 生成目标目录，必须显式给出 | 报错退出 |
| `-preset` | 场景预设 | 未给 `-topic` 时用 `minimal` |
| `-topic` | 主题原子，可重复或逗号分隔 | 空 |
| `-seed` | 确定性随机种子 | `20261211` |
| `-count` | `bulk-random` 的仓库数量 | `3` |
| `-append` | 防重增量追加 | 关闭 |
| `-reset` | 重置标记目录后重建 | 关闭 |
| `-json` | 输出稳定 JSON | 关闭 |

## 产物布局

```text
<out>/
  .eucli-testdata.json       # 生成器标记
  config.json                # 服务端配置
  client-config.json         # 命令行参考配置
  data/
    service-profile.json     # 服务画像（端口 + 钥匙）
    repositories.json        # 空仓库清单
    repository/              # 仓库落盘根目录
  basic-repo/                # 主题原子按需出现
  multi-lang-repo/
  bulk-random/
  corrupt-config/
```

## 构建与自测

```powershell
go -C .dev-tools test ./eucli-testdata/...
```

单元测试覆盖路径防线、标记与生命周期、种子确定性、四颗主题原子的结构与内容，
以及同参数两次生成完全等价的复证。
