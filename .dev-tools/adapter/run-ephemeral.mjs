#!/usr/bin/env node
// eucli-run 的隔离调度胶水：打包与测试全部在 eucli-cf 临时分支内执行。
// 它不写任何磁盘文件、不依赖 node_modules，与主源码树和 C 盘临时区零接触。

import { spawn } from 'node:child_process'
import path from 'node:path'
import process from 'node:process'
import { fileURLToPath } from 'node:url'

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..')
const ephemeralPrefix = '000-ephemeral/'
const packagePrefix = '000-ephemeral/pkg-'

const usage = [
  '用法: node .dev-tools/adapter/run-ephemeral.mjs <子命令>',
  '  package                       在临时分支内正式打包，输出含 branch 的单行成品 JSON',
  '  package-cleanup [branch]      退役指定临时分支；省略时清理全部遗留打包分支',
  '  server-test | cli-test | guard-test',
  '                                在临时分支内运行对应模块的回归测试',
].join('\n')

// Windows 的 eucli-cf 是 .cmd shim，必须交给 cmd.exe 执行，参数逐项加引号防拆词。
function cmdQuote(value) {
  return `"${String(value).replace(/"/g, '""')}"`
}

// spawnCf 统一调度 eucli-cf：stderr 始终实时转发，stdout 可按需缓冲给调用方解析。
function spawnCf(args, cwd, { bufferStdout = true } = {}) {
  return new Promise((resolve, reject) => {
    const [program, programArgs, options] = process.platform === 'win32'
      ? [
          'cmd.exe',
          ['/d', '/s', '/c', ['eucli-cf.cmd', ...args.map(cmdQuote)].join(' ')],
          { windowsVerbatimArguments: true },
        ]
      : ['eucli-cf', args, {}]
    const child = spawn(program, programArgs, { cwd, windowsHide: true, ...options })
    let stdout = ''
    let stderr = ''
    child.stdout.on('data', (chunk) => {
      if (bufferStdout) {
        stdout += chunk
      } else {
        process.stdout.write(chunk)
      }
    })
    child.stderr.on('data', (chunk) => {
      stderr += chunk
      process.stderr.write(chunk)
    })
    child.on('error', reject)
    child.on('close', (code) => resolve({ code, stdout, stderr }))
  })
}

function parseJson(raw, context) {
  try {
    return JSON.parse(raw)
  } catch (error) {
    throw new Error(`${context}输出不是合法 JSON: ${error.message}`)
  }
}

async function cfJson(args, cwd) {
  const { code, stdout, stderr } = await spawnCf(args, cwd)
  if (code !== 0) {
    // 失败时优先呈现 eucli-cf 自己给出的 reason，其次才是原始输出。
    let reason = ''
    try {
      reason = String(JSON.parse(stdout).reason || '').trim()
    } catch {
      reason = ''
    }
    throw new Error(reason || stderr.trim() || stdout.trim() || `eucli-cf ${args.join(' ')} 退出码 ${code}`)
  }
  const parsed = parseJson(stdout, `eucli-cf ${args.join(' ')} `)
  if (parsed.state === 'failed') {
    throw new Error(parsed.reason || `eucli-cf ${args.join(' ')} 报告失败`)
  }
  return parsed
}

async function waitJob(jobId, cwd) {
  for (let round = 0; round < 6; round += 1) {
    const job = await cfJson(['wait', jobId, '--timeout', '300'], cwd)
    if (job.state === 'running') {
      continue
    }
    if (job.state !== 'succeeded') {
      throw new Error(`作业 ${jobId} 未成功: ${job.state || '未知状态'}${job.reason ? ` (${job.reason})` : ''}`)
    }
    return job
  }
  throw new Error(`作业 ${jobId} 等待超时`)
}

async function retireBranch(branch, cwd) {
  const job = await cfJson(['branch', 'retire', branch], cwd)
  await waitJob(job.id, cwd)
  process.stderr.write(`[cf-ephemeral] retired ${branch}\n`)
}

// 开临时分支：返回作业号，供调用方在后续失败时决定是否退役。
async function startBranch(branch, cwd) {
  const job = await cfJson(['branch', 'new', branch], cwd)
  return job.id
}

// 等临时分支就绪：拿到工作树，并确认依赖准备未失败。
async function awaitBranch(jobId, branch, cwd) {
  const finished = await waitJob(jobId, cwd)
  const worktree = String(finished.result?.worktree || '').trim()
  if (!worktree) {
    throw new Error(`临时分支 ${branch} 未返回工作树路径`)
  }
  if (finished.result?.depsStatus === 'failed') {
    throw new Error(`临时分支 ${branch} 依赖准备失败`)
  }
  return worktree
}

function ephemeralBranch(kind) {
  return `${ephemeralPrefix}${kind}-${Date.now().toString(36)}-${process.pid}`
}

// 在临时分支里执行命令：package 缓冲 stdout 交给上层解析，测试则实时透传。
async function execInBranch(branch, worktree, command, { captureStdout }) {
  const result = await spawnCf(['exec', '--branch', branch, '--', ...command], worktree, {
    bufferStdout: captureStdout,
  })
  if (result.code !== 0) {
    const detail = result.stderr.trim()
    throw new Error(
      `在临时分支 ${branch} 执行 ${command.join(' ')} 失败（退出码 ${result.code}）${detail ? `: ${detail}` : ''}`,
    )
  }
  return result.stdout
}

async function cmdPackage() {
  const branch = ephemeralBranch('pkg')
  let jobId = ''
  try {
    jobId = await startBranch(branch, repoRoot)
    const worktree = await awaitBranch(jobId, branch, repoRoot)
    const raw = await execInBranch(
      branch,
      worktree,
      ['go', '-C', '.dev-tools/adapter', 'run', './cmd/adapter', 'package'],
      { captureStdout: true },
    )
    const parsed = parseJson(raw, 'package 子命令')
    if (!parsed.zipPath) {
      throw new Error('package 子命令未返回 zipPath')
    }
    process.stdout.write(`${JSON.stringify({ ...parsed, branch })}\n`)
  } catch (error) {
    if (jobId) {
      await retireBranch(branch, repoRoot).catch((retireError) => {
        process.stderr.write(`[cf-ephemeral] 退役 ${branch} 失败: ${retireError.message}\n`)
      })
    }
    throw error
  }
}

async function cmdPackageCleanup() {
  const targetBranch = String(process.argv[3] || '').trim()
  const retired = []
  if (targetBranch) {
    if (!targetBranch.startsWith(packagePrefix)) {
      throw new Error(`拒绝退役非临时打包分支: ${targetBranch}`)
    }
    await retireBranch(targetBranch, repoRoot)
    retired.push(targetBranch)
  } else {
    const status = await cfJson(['status'], repoRoot)
    const leftovers = (status.branches || [])
      .map((item) => String(item.name || ''))
      .filter((name) => name.startsWith(packagePrefix))
    for (const name of leftovers) {
      await retireBranch(name, repoRoot)
      retired.push(name)
    }
  }
  process.stdout.write(`${JSON.stringify({ status: 'ok', retired })}\n`)
}

async function cmdModuleTest(mod) {
  const branch = ephemeralBranch('test')
  let jobId = ''
  try {
    jobId = await startBranch(branch, repoRoot)
    const worktree = await awaitBranch(jobId, branch, repoRoot)
    await execInBranch(branch, worktree, ['go', '-C', mod, 'test', './...'], { captureStdout: false })
  } finally {
    if (jobId) {
      await retireBranch(branch, repoRoot)
    }
  }
}

const subcommands = {
  package: cmdPackage,
  'package-cleanup': cmdPackageCleanup,
  'server-test': () => cmdModuleTest('server'),
  'cli-test': () => cmdModuleTest('cli'),
  'guard-test': () => cmdModuleTest('guard'),
}

async function main() {
  const subcommand = process.argv[2]
  const handler = subcommands[subcommand]
  if (!handler) {
    process.stderr.write(`${subcommand ? `未知子命令: ${subcommand}` : '缺少子命令'}\n${usage}\n`)
    process.exitCode = 1
    return
  }
  try {
    await handler()
  } catch (error) {
    process.stderr.write(`[cf-ephemeral] ${error.message}\n`)
    process.exitCode = 1
  }
}

await main()
