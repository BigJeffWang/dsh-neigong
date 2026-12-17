import { createHash } from 'node:crypto'
import { execFileSync } from 'node:child_process'
import { existsSync, mkdirSync, readFileSync, readdirSync, writeFileSync, unlinkSync } from 'node:fs'
import path from 'node:path'
import { workbenchSnapshot } from './workbench-snapshot.mjs'
import { fileURLToPath } from 'node:url'

const here = path.dirname(fileURLToPath(import.meta.url))
const dest = path.resolve(here, '../server/internal/api/connectpkg')
const agent = process.env.AGENT_ROOT || path.resolve(here, '../../agent')
const manifest = path.join(agent, 'packages/enterprise/connect/package.json')
const digest = bytes => createHash('sha256').update(bytes).digest('hex')
const lock = path.join(dest, 'snapshot.json')

// Standalone Server checkouts use the same verified, vendored build as go:embed.
if (process.argv.includes('--verify') || !existsSync(manifest)) {
  if (process.env.AGENT_ROOT && !existsSync(manifest)) throw Error('AGENT_ROOT does not contain the Ent Agent plugin')
  workbenchSnapshot(agent, true)
  const expected = JSON.parse(readFileSync(lock, 'utf8'))
  for (const [file, hash] of Object.entries(expected)) {
    if (digest(readFileSync(path.join(dest, file))) !== hash) throw Error('Plugin snapshot mismatch: ' + file)
  }
  if (existsSync(path.join(dest, 'assets'))) {
    for (const name of readdirSync(path.join(dest, 'assets'))) {
      if (!expected['assets/' + name]) throw Error('Unexpected plugin asset: ' + name)
    }
  }
  console.log('Verified embedded Ent Agent plugin')
} else {
  execFileSync('pnpm', ['run', 'build:artifacts'], {
    cwd: agent,
    stdio: 'inherit',
    shell: process.platform === 'win32',
  })
  workbenchSnapshot(agent, false)
  const pkg = JSON.parse(readFileSync(manifest, 'utf8'))
  const lib = path.join(path.dirname(manifest), 'lib')
  const files = new Map()
  files.set('index.js', readFileSync(path.join(lib, 'index.js')))
  const browser = readFileSync(path.join(lib, 'client.js'), 'utf8')
  if (!browser.includes(pkg.name)) throw Error('Missing browser module registration')
  files.set('client.js', browser.replaceAll(pkg.name, '__ENT_CONNECT_PACKAGE__').replace(/^\/\/# sourceMappingURL=.*$/gm, ''))
  files.set('client-manifest.json', JSON.stringify(pkg.dsh.client, null, 2) + '\n')
  if (existsSync(path.join(lib, 'assets'))) {
    for (const name of readdirSync(path.join(lib, 'assets'))) {
      files.set('assets/' + name, readFileSync(path.join(lib, 'assets', name)))
    }
  }
  mkdirSync(path.join(dest, 'assets'), { recursive: true })
  const checksum = {}
  for (const [name, bytes] of files) {
    writeFileSync(path.join(dest, name), bytes)
    checksum[name] = digest(bytes)
  }
  for (const name of readdirSync(path.join(dest, 'assets'))) {
    if (!files.has('assets/' + name)) unlinkSync(path.join(dest, 'assets', name))
  }
  writeFileSync(lock, JSON.stringify(checksum, null, 2) + '\n')
  console.log('Synchronized desktop host, browser and artwork into Server')
}
