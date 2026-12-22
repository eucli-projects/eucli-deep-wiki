#!/usr/bin/env bash
# Linux/macOS 统一动作调度器（对应 .dev-tools/run-actions.ps1）：
# 直接以 eucli-run.json 为单一事实源，递归展开组合动作并按顺序执行，透传第一个非零退出码。
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$REPO_ROOT"

if [[ $# -eq 0 || "${1:-}" == "--help" || "${1:-}" == "-h" ]]; then
  echo "用法: $0 [--list | <action>...]"
  exit 0
fi

if [[ "$1" == "--list" ]]; then
  python3 -c '
import json
m = json.load(open("eucli-run.json", encoding="utf-8"))
for k in (m.get("actions") or {}):
    print(k)
'
  exit 0
fi

python3 - "$@" <<'PY'
import json, shlex, subprocess, sys

actions = json.load(open("eucli-run.json", encoding="utf-8")).get("actions") or {}
marker = ".dev-tools/run-actions.ps1"

def run_action(name: str, stack: set[str]) -> None:
    if name in stack:
        sys.stderr.write(f"eucli-run.json 动作存在循环引用: {name}\n")
        sys.exit(1)
    spec = actions.get(name)
    if spec is None:
        sys.stderr.write(f"eucli-run.json 未登记动作: {name}\n")
        sys.exit(1)
    cmd = spec if isinstance(spec, str) else spec["command"]
    if marker in cmd:
        tokens = shlex.split(cmd)
        idx = tokens.index(marker)
        for sub in tokens[idx + 1:]:
            run_action(sub, stack | {name})
        return
    print(f"[eucli-run] {name}", flush=True)
    proc = subprocess.run(["bash", "-c", cmd])
    if proc.returncode != 0:
        sys.exit(proc.returncode)

for arg in sys.argv[1:]:
    run_action(arg, set())
PY
