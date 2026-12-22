#!/usr/bin/env bash
# Linux/macOS 统一动作调度器（对应 .dev-tools/run-actions.ps1）：
# 按 eucli-run.json 中登记的动作名顺序执行，透传第一个非零退出码。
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

run_action() {
  local name="$1"
  case "$name" in
    verify-static)
      for sub in atom-static-lint atom-secret-scan atom-version-check; do
        run_action "$sub"
      done
      ;;
    verify-unit)
      for sub in atom-test-server atom-test-cli atom-test-property atom-test-guard atom-test-tools atom-test-devtools; do
        run_action "$sub"
      done
      ;;
    verify-fast)
      for sub in verify-static atom-test-property atom-test-devtools; do
        run_action "$sub"
      done
      ;;
    verify-instances)
      run_action atom-inst-server
      ;;
    verify-all)
      for sub in verify-static verify-unit verify-instances atom-inst-testdata; do
        run_action "$sub"
      done
      ;;
    *)
      local cmd
      cmd="$(python3 -c '
import json, sys
m = json.load(open("eucli-run.json", encoding="utf-8"))
a = (m.get("actions") or {}).get(sys.argv[1])
if a is None:
    sys.stderr.write("eucli-run.json 未登记动作: " + sys.argv[1] + "\n")
    sys.exit(1)
print(a if isinstance(a, str) else a["command"])
' "$name")"
      echo "[eucli-run] $name"
      bash -c "$cmd"
      ;;
  esac
}

for act in "$@"; do
  run_action "$act"
done
