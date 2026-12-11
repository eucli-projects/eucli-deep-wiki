# 按 eucli-run.json 中登记的动作名顺序调度，透传第一个非零退出码。
# 供 eucli-run 的薄封装动作（verify-static / verify-unit）统一复用。
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true, Position = 0, ValueFromRemainingArguments = $true)]
    [string[]]$ActionNames
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$manifestPath = Join-Path $root 'eucli-run.json'
$manifest = Get-Content -Raw -LiteralPath $manifestPath | ConvertFrom-Json

foreach ($name in $ActionNames) {
    $action = $manifest.actions.$name
    if ($null -eq $action) {
        Write-Error "eucli-run.json 未登记动作: $name"
        exit 1
    }
    $command = if ($action -is [string]) { $action } else { $action.command }
    if ([string]::IsNullOrWhiteSpace($command)) {
        Write-Error "动作 $name 缺少 command"
        exit 1
    }
    Write-Host "[eucli-run] $name"
    $process = [System.Diagnostics.ProcessStartInfo]::new('cmd.exe')
    $process.Arguments = '/d /c ' + $command
    $process.UseShellExecute = $false
    $process.WorkingDirectory = $root
    $child = [System.Diagnostics.Process]::Start($process)
    $child.WaitForExit()
    if ($child.ExitCode -ne 0) {
        exit $child.ExitCode
    }
}
exit 0
