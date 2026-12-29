const assert = require('node:assert/strict')
const { spawn, spawnSync } = require('node:child_process')
const { once } = require('node:events')
const { chmodSync, copyFileSync, mkdtempSync, rmSync, statSync } = require('node:fs')
const { tmpdir } = require('node:os')
const { join } = require('node:path')
const { test } = require('node:test')
const binaries = require('../bin/socialbu.cjs')

const windows = process.platform === 'win32'
const launcher = require.resolve('../bin/socialbu.cjs')

function fixture(t) {
  const dir = mkdtempSync(join(tmpdir(), 'socialbu test '))
  t.after(() => rmSync(dir, { recursive: true, force: true }))
  const shim = join(dir, 'socialbu.cjs')
  const binary = join(dir, binaries[process.platform + '/' + process.arch])
  copyFileSync(launcher, shim)
  copyFileSync(process.execPath, binary)
  return { binary, shim }
}

function simulate(code) {
  const preload = 'data:text/javascript,' + encodeURIComponent(code)
  return spawnSync(process.execPath, ['--import', preload, launcher], { encoding: 'utf8' })
}

test('selects the Go binary for each supported platform', () => {
  for (const [platform, os] of Object.entries({ darwin: 'darwin', linux: 'linux', win32: 'windows' })) {
    for (const [arch, goarch] of Object.entries({ x64: 'amd64', arm64: 'arm64' })) {
      const child = simulate(`
        import cp from 'node:child_process'
        Object.defineProperty(process, 'platform', { value: '${platform}' })
        Object.defineProperty(process, 'arch', { value: '${arch}' })
        cp.spawnSync = file => { process.stdout.write(file); return { status: 0 } }
      `)
      assert.equal(child.status, 0, child.stderr)
      assert.equal(child.stdout, join(__dirname, '../bin', `socialbu_${os}_${goarch}${platform === 'win32' ? '.exe' : ''}`))
    }
  }
})

test('unsupported platforms and missing executables fail on stderr', () => {
  for (const code of ["Object.defineProperty(process, 'platform', { value: 'freebsd' })", '']) {
    const child = simulate(code)
    assert.equal(child.status, 1)
    assert.match(child.stderr, code ? /freebsd/ : /ENOENT/)
  }
})

test('preserves arguments, stdin, separate output streams and exit code', t => {
  const { shim } = fixture(t)
  const args = ['two words', '"quoted"', '🌍', '--flag', '$HOME']
  const script = `
    process.stdout.write(JSON.stringify(process.argv.slice(1)))
    process.stderr.write(require('fs').readFileSync(0))
    process.exitCode = 42
  `
  const child = spawnSync(process.execPath, [shim, '-e', script, '--', ...args], { input: 'stdin', encoding: 'utf8' })
  assert.equal(child.status, 42, child.stderr)
  assert.deepEqual(JSON.parse(child.stdout), args)
  assert.equal(child.stderr, 'stdin')
})

test('restores execute permissions', { skip: windows }, t => {
  const { shim, binary } = fixture(t)
  chmodSync(binary, 0o644)
  const child = spawnSync(process.execPath, [shim, '--version'])
  assert.equal(child.status, 0)
  assert.equal(statSync(binary).mode & 0o777, 0o755)
})

test('reports chmod failure', { skip: windows }, () => {
  const child = simulate(`
    import cp from 'node:child_process'
    import fs from 'node:fs'
    cp.spawnSync = () => ({ error: { code: 'EACCES' } })
    fs.chmodSync = () => { throw new Error('EROFS') }
  `)
  assert.equal(child.status, 1)
  assert.match(child.stderr, /EROFS/)
})

test('interrupt stops the CLI and launcher', { timeout: 15000 }, async t => {
  const { shim } = fixture(t)
  const child = spawn(process.execPath, [shim, '-e', 'console.log(process.pid); setInterval(() => {}, 1000)'])
  const exit = once(child, 'exit')
  const [pid] = await once(child.stdout, 'data')
  process.kill(Number(pid), 'SIGINT')
  const [status] = await exit
  // Windows implements process.kill with TerminateProcess.
  assert.equal(status, windows ? 1 : 130)
})
