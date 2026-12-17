import assert from 'node:assert/strict'
import { test } from 'node:test'
import { resolveNodeInterpreter, satisfiesNodeRange } from '../lib/runtime.js'

const REA_RANGE = '^22.23.4 || ^24.22.1 || >=26.12.1'

test('satisfiesNodeRange 精确复现 rea-agents 版本门槛（24.21.0 拒启，24.23.0 通过）', () => {
  assert.equal(satisfiesNodeRange('24.21.0', REA_RANGE), false)
  assert.equal(satisfiesNodeRange('v24.22.1', REA_RANGE), true)
  assert.equal(satisfiesNodeRange('v24.23.0', REA_RANGE), true)
  assert.equal(satisfiesNodeRange('22.23.4', REA_RANGE), true)
  assert.equal(satisfiesNodeRange('22.23.3', REA_RANGE), false)
  assert.equal(satisfiesNodeRange('26.5.0', REA_RANGE), false)
  assert.equal(satisfiesNodeRange('26.12.1', REA_RANGE), true)
})

test('resolveNodeInterpreter 在 Electron 桌面端满足版本时自动开启 ELECTRON_RUN_AS_NODE', () => {
  const res = resolveNodeInterpreter({
    requiredRange: REA_RANGE,
    execPath: '/Applications/DSH.app/Contents/MacOS/DSH',
    versions: { node: '24.23.0', electron: '44.7.0' },
    env: { PATH: '' },
    platform: 'darwin',
    exists: (p) => p === '/Applications/DSH.app/Contents/MacOS/DSH',
  })
  assert.equal(res.ok, true)
  assert.equal(res.electronRunAsNode, true)
  assert.equal(res.version, 'v24.23.0')
})

test('resolveNodeInterpreter 宿主是 24.21.0 时自动回退寻找外部合格 Node', () => {
  const res = resolveNodeInterpreter({
    requiredRange: REA_RANGE,
    execPath: '/old/node-24.21.0',
    versions: { node: '24.21.0' },
    env: { PATH: '/opt/node24/bin' },
    platform: 'darwin',
    exists: (p) => p === '/old/node-24.21.0' || p === '/opt/node24/bin/node',
    probeVersion: (p) => (p === '/opt/node24/bin/node' ? 'v24.23.0' : 'v24.21.0'),
  })
  assert.equal(res.ok, true)
  assert.equal(res.path, '/opt/node24/bin/node')
  assert.equal(res.electronRunAsNode, false)
})

test('resolveNodeInterpreter 找不到合格 Node 时返回清晰的中文修复建议', () => {
  const res = resolveNodeInterpreter({
    requiredRange: REA_RANGE,
    execPath: '/old/node-24.21.0',
    versions: { node: '24.21.0' },
    env: { PATH: '' },
    platform: 'darwin',
    exists: (p) => p === '/old/node-24.21.0',
    probeVersion: () => 'v24.21.0',
  })
  assert.equal(res.ok, false)
  assert.match(res.error, /24\.23\.0/)
  assert.match(res.error, /nodeCommand/)
})

test('resolveNodeInterpreter 在 Windows 平台按 win32 路径与分号 PATH 查找外部合格 Node', () => {
  const target = 'C:\\Program Files\\nodejs\\node.exe'
  const res = resolveNodeInterpreter({
    requiredRange: REA_RANGE,
    execPath: 'C:\\old\\node.exe',
    versions: { node: '24.21.0' },
    env: { PATH: 'C:\\tools;C:\\Program Files\\nodejs' },
    platform: 'win32',
    exists: (p) => p === 'C:\\old\\node.exe' || p === target,
    probeVersion: (p) => (p === target ? 'v24.23.0' : 'v24.21.0'),
  })
  assert.equal(res.ok, true)
  assert.equal(res.path, target)
  assert.equal(res.electronRunAsNode, false)
})
