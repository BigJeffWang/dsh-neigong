/**
 * REA 运行时寻址、Node 版本强校验（对齐 rea-agents engines.node）、Electron 桌面宿主适配与体检。
 */
import { createRequire } from 'node:module'
import { existsSync, readFileSync } from 'node:fs'
import { spawnSync } from 'node:child_process'
import { dirname, join, posix as posixPath, resolve as resolvePath, win32 as win32Path } from 'node:path'
import { fileURLToPath } from 'node:url'
import { BLOCKED_PROCESS_FAMILIES, resolveProcessFamilies } from './profiles.js'

const require = createRequire(import.meta.url)
const MODULE_DIR = dirname(fileURLToPath(import.meta.url))
export const UPSTREAM_PACKAGE = 'rea-agents'

export function parseVersion(text) {
  const match = /v?(\d+)\.(\d+)\.(\d+)/.exec(String(text ?? ''))
  return match === null ? undefined : [Number(match[1]), Number(match[2]), Number(match[3])]
}

export function compareVersion(left, right) {
  for (let i = 0; i < 3; i += 1) {
    const a = left[i] ?? 0
    const b = right[i] ?? 0
    if (a !== b) return a > b ? 1 : -1
  }
  return 0
}

/**
 * 判断版本号是否满足 npm `engines.node` 范围（如 `^22.23.4 || ^24.22.1 || >=26.12.1`）。
 */
export function satisfiesNodeRange(version, range) {
  const current = parseVersion(version)
  if (current === undefined) return false
  if (typeof range !== 'string' || range.trim() === '') return true
  return range.split('||').some((branch) => {
    const normalized = branch
      .trim()
      .replace(/(>=|<=|>|<|~|\^)\s+/g, '$1')
    if (normalized === '' || normalized === '*' || normalized.toLowerCase() === 'x') return true
    const parts = normalized.split(/\s+/).filter(Boolean)
    if (parts.length === 0) return false
    return parts.every((token) => {
      if (token === '*' || token.toLowerCase() === 'x') return true
      const wild = /^v?(\d+)(?:\.(\d+|x|X|\*))?(?:\.(\d+|x|X|\*))?$/.exec(token)
      if (wild && (!wild[2] || /^[xX*]$/.test(wild[2]) || /^[xX*]$/.test(wild[3] ?? ''))) {
        const major = Number(wild[1])
        if (!wild[2] || /^[xX*]$/.test(wild[2])) return current[0] === major
        return current[0] === major && current[1] === Number(wild[2])
      }
      const m = /^(>=|>|<=|<|~|\^)?v?(\d+)(?:\.(\d+))?(?:\.(\d+))?$/.exec(token)
      if (!m) return false
      const op = m[1] ?? '='
      const hasMinor = m[3] !== undefined
      const floor = [Number(m[2]), Number(m[3] ?? 0), Number(m[4] ?? 0)]
      const ord = compareVersion(current, floor)
      switch (op) {
        case '>': return ord > 0
        case '>=': return ord >= 0
        case '<': return ord < 0
        case '<=': return ord <= 0
        case '^':
          if (floor[0] > 0) return ord >= 0 && current[0] === floor[0]
          if (floor[1] > 0) return ord >= 0 && current[0] === 0 && current[1] === floor[1]
          return ord === 0
        case '~':
          return hasMinor
            ? ord >= 0 && current[0] === floor[0] && current[1] === floor[1]
            : ord >= 0 && current[0] === floor[0]
        default: return ord === 0
      }
    })
  })
}

/** 读取指定 rea-agents 根目录的清单与启动脚本。 */
export function inspectReaRoot(rootDir) {
  if (!rootDir) return undefined
  const root = resolvePath(rootDir)
  const script = join(root, 'scripts', 'rea.mjs')
  const pkgPath = join(root, 'package.json')
  if (!existsSync(script) || !existsSync(pkgPath)) return undefined
  try {
    const manifest = JSON.parse(readFileSync(pkgPath, 'utf8'))
    if (manifest?.name !== UPSTREAM_PACKAGE) return undefined
    return {
      root,
      script,
      version: String(manifest.version ?? 'unknown'),
      nodeRange: typeof manifest?.engines?.node === 'string' ? manifest.engines.node : undefined,
      skillDir: join(root, 'skills', 'reverse-engineer-anything'),
    }
  } catch {
    return undefined
  }
}

/**
 * 定位本地已安装的 rea-agents：
 * 显式 config.agentsPath → 环境变量 REA_AGENTS_HOME → 本包锁定依赖 → 上级目录开发态兜底。
 */
export function locateReaPackage(config = {}, env = process.env) {
  if (typeof config.agentsPath === 'string' && config.agentsPath.trim() !== '') {
    const hit = inspectReaRoot(config.agentsPath.trim())
    if (hit) return hit
  }
  const fromEnv = typeof env.REA_AGENTS_HOME === 'string' ? env.REA_AGENTS_HOME.trim() : ''
  if (fromEnv !== '') {
    const hit = inspectReaRoot(fromEnv)
    if (hit) return hit
  }
  try {
    const pkgJson = require.resolve(`${UPSTREAM_PACKAGE}/package.json`)
    const hit = inspectReaRoot(dirname(pkgJson))
    if (hit) return hit
  } catch {
    // fall through
  }
  return inspectReaRoot(resolvePath(MODULE_DIR, '..'))
}

function defaultProbeNodeVersion(execPath, isElectronSelf) {
  try {
    const env = isElectronSelf ? { ...process.env, ELECTRON_RUN_AS_NODE: '1' } : process.env
    const res = spawnSync(execPath, ['--version'], { encoding: 'utf8', timeout: 5000, windowsHide: true, env })
    if (res.error || res.status !== 0) return undefined
    const out = String(res.stdout ?? '').trim()
    return parseVersion(out) ? out : undefined
  } catch {
    return undefined
  }
}

/**
 * 为 rea-agents 子进程选择兼容的 Node 解释器，自动处理 Electron 桌面宿主。
 */
export function resolveNodeInterpreter(options = {}) {
  const {
    config = {},
    env = process.env,
    platform = process.platform,
    execPath = process.execPath,
    versions = process.versions,
    requiredRange,
    exists = existsSync,
    probeVersion = defaultProbeNodeVersion,
  } = options

  const pathOps = platform === 'win32' ? win32Path : posixPath
  const exe = platform === 'win32' ? 'node.exe' : 'node'
  const candidates = []
  const normalizeCommand = (value) => {
    const trimmed = value.trim()
    return /[\\/]/.test(trimmed) ? pathOps.resolve(trimmed) : trimmed
  }
  const push = (value, isElectron = false) => {
    if (typeof value !== 'string' || value.trim() === '') return
    const p = normalizeCommand(value)
    if (!candidates.some((c) => c.path === p)) candidates.push({ path: p, isElectron })
  }

  const explicit = typeof config.nodeCommand === 'string' && config.nodeCommand.trim() !== ''
    ? normalizeCommand(config.nodeCommand)
    : ''
  if (explicit) push(explicit, false)
  if (typeof env.DSH_NEIGONG_LEGACY_PROBE_NODE === 'string' && env.DSH_NEIGONG_LEGACY_PROBE_NODE.trim() !== '') {
    push(env.DSH_NEIGONG_LEGACY_PROBE_NODE, false)
  } else if (typeof env.DSH_LEGACY_PROBE_NODE === 'string' && env.DSH_LEGACY_PROBE_NODE.trim() !== '') {
    push(env.DSH_LEGACY_PROBE_NODE, false)
  }

  const runningInElectron = Boolean(versions?.electron)
  // 若当前宿主本身 Node 满足版本范围，优先复用（Electron 宿主自动补 ELECTRON_RUN_AS_NODE=1）
  if (versions?.node && satisfiesNodeRange(versions.node, requiredRange)) {
    push(execPath, runningInElectron)
  }

  for (const dir of String(env.PATH ?? '').split(platform === 'win32' ? ';' : ':')) {
    if (dir.trim() !== '') push(pathOps.join(dir.trim(), exe), false)
  }
  if (platform === 'win32') {
    for (const key of ['ProgramFiles', 'ProgramFiles(x86)']) {
      if (env[key]) push(pathOps.join(env[key], 'nodejs', exe), false)
    }
  } else {
    push('/opt/homebrew/bin/node', false)
    push('/usr/local/bin/node', false)
    push('/usr/bin/node', false)
  }
  const normalizedExecPath = normalizeCommand(execPath)
  if (!candidates.some((c) => c.path === normalizedExecPath)) {
    push(execPath, runningInElectron)
  }

  const rejected = []
  for (const candidate of candidates) {
    if (/[\\/]/.test(candidate.path) && !exists(candidate.path)) continue
    const ver = candidate.path === normalizedExecPath && versions?.node
      ? `v${versions.node}`
      : probeVersion(candidate.path, candidate.isElectron)
    if (!ver) continue
    if (satisfiesNodeRange(ver, requiredRange)) {
      return {
        ok: true,
        path: candidate.path,
        version: ver,
        electronRunAsNode: candidate.isElectron,
        rejected,
      }
    }
    rejected.push({ path: candidate.path, version: ver })
  }

  return {
    ok: false,
    hostNodeVersion: versions?.node ? `v${versions.node}` : 'unknown',
    requiredRange: requiredRange ?? '未声明',
    rejected,
    error: [
      `未找到满足 REA 运行要求的 Node 版本（需要 ${requiredRange ?? '受支持版本'}，当前宿主为 v${versions?.node ?? 'unknown'}）。`,
      '解决方式：① 升级到内功台最新版桌面客户端（内置 Node 24.23.0+）；或 ② 安装 Node 24.22.1+ LTS 并在插件配置 `nodeCommand`（或环境变量 `DSH_NEIGONG_LEGACY_PROBE_NODE`）中指定路径。',
    ].join(' '),
  }
}

/** 生成用于 `/probe doctor` 与 UI 面板的环境体检报告。 */
export function buildDoctorReport(config = {}, live = {}) {
  const rea = locateReaPackage(config)
  const node = resolveNodeInterpreter({ config, requiredRange: rea?.nodeRange })
  const families = resolveProcessFamilies(config)
  return {
    ok: Boolean(rea && node.ok),
    rea: rea
      ? { installed: true, version: rea.version, root: rea.root, nodeRange: rea.nodeRange ?? 'any' }
      : { installed: false, error: '未找到 rea-agents 依赖包，请从企业应用市场重新安装 @dsh-neigong/legacy-probe。' },
    node,
    security: {
      processFamilies: families,
      blockedFamilies: BLOCKED_PROCESS_FAMILIES,
      outputSchemaProfile: 'off',
      cwdAllow: Array.isArray(config.cwdAllow) ? config.cwdAllow : [],
    },
    daemon: {
      running: Boolean(live.running),
      ready: Boolean(live.ready),
      url: live.url || undefined,
      toolCount: live.toolCount ?? 0,
      activeSessions: live.activeSessions ?? 0,
    },
  }
}
