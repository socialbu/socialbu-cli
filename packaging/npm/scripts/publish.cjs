const assert = require('node:assert/strict')
const { execFileSync } = require('node:child_process')
const { appendFileSync, readdirSync } = require('node:fs')
const { resolve } = require('node:path')
const { setTimeout: sleep } = require('node:timers/promises')
const { parseArgs } = require('node:util')
const versionFromTag = require('./check-tag.cjs')

const registry = 'https://registry.npmjs.org'

function older(version, current) {
  const parts = v => v.replace('-', '.').split('.')
  const a = parts(version)
  const b = parts(current)
  for (let i = 0; i < Math.min(a.length, b.length); i++) {
    if (a[i] === b[i]) continue
    const numericA = /^\d+$/.test(a[i])
    const numericB = /^\d+$/.test(b[i])
    if (numericA !== numericB) return numericA
    return numericA ? BigInt(a[i]) < BigInt(b[i]) : a[i] < b[i]
  }
  // Stable versions outrank prereleases. Otherwise a shorter prefix sorts first.
  return b.length === 3 ? a.length > 3 : a.length > 3 && a.length < b.length
}

async function metadata(request, wait, deadline) {
  for (let attempt = 0; ; attempt++) {
    const remaining = deadline - Date.now()
    if (remaining <= 0) throw new Error('Registry visibility timed out')
    let response
    try {
      response = await request(registry + '/socialbu', { signal: AbortSignal.timeout(Math.min(15000, remaining)) })
    } catch (error) {
      if (attempt === 3) throw error
    }
    if (response?.ok) {
      const record = await response.json()
      assert.equal(record.name, 'socialbu')
      for (const field of ['versions', 'dist-tags']) {
        assert(record[field] && typeof record[field] === 'object' && !Array.isArray(record[field]))
      }
      return record
    }
    if (response && (attempt === 3 || (response.status !== 429 && response.status < 500))) {
      throw new Error(`Registry returned HTTP ${response.status}`)
    }
    await wait(1000 * 2 ** attempt)
  }
}

async function publish(version, tarball, { request = fetch, run = execFileSync, wait = sleep } = {}) {
  for (let attempt = 0; ; attempt++) {
    const record = await metadata(request, wait, Infinity)
    if (Object.hasOwn(record.versions, version)) return 'skipped'
    let tag = version.includes('-') ? 'next' : 'latest'
    const current = record['dist-tags'][tag]
    if (current && older(version, current)) tag = 'previous'
    try {
      run('npm', ['publish', tarball, '--access', 'public', '--tag', tag, '--provenance', '--registry', registry],
        { stdio: ['ignore', 'inherit', 'pipe'] })
      break
    } catch (error) {
      const message = String(error.stderr || error.message)
      const transient = /\b(E(?:429|5\d\d|CONNRESET|CONNREFUSED|TIMEDOUT|AI_AGAIN|PIPE|NETWORK|HOSTUNREACH)|FETCH_ERROR)\b/
      if (attempt === 3 || !transient.test(message) || /E401|E403|ENEEDAUTH|OIDC/i.test(message)) throw error
      await wait(1000 * 2 ** attempt)
    }
  }

  const deadline = Date.now() + 300000
  while (Date.now() < deadline) {
    const record = await metadata(request, wait, deadline)
    if (Object.hasOwn(record.versions, version)) return 'published'
    await wait(Math.min(5000, Math.max(0, deadline - Date.now())))
  }
  throw new Error(`socialbu@${version} did not appear on npm`)
}

async function main() {
  const { tag, dir } = parseArgs({ options: { tag: { type: 'string' }, dir: { type: 'string' } } }).values
  const version = versionFromTag(tag)
  let status = 'failed'
  try {
    const files = readdirSync(dir).filter(file => file.endsWith('.tgz'))
    assert.equal(files.length, 1, 'Expected one npm tarball')
    const tarball = resolve(dir, files[0])
    const pkg = JSON.parse(execFileSync('tar', ['-xOzf', tarball, 'package/package.json']))
    assert.equal(pkg.name, 'socialbu')
    assert.equal(pkg.version, version)
    status = await publish(version, tarball)
  } catch (error) {
    if (/E401|E403|ENEEDAUTH|OIDC/i.test(error.message)) status += ' (npm authentication)'
    throw error
  } finally {
    const summary = `socialbu@${version}: ${status}\n`
    process.stdout.write(summary)
    if (process.env.GITHUB_STEP_SUMMARY) appendFileSync(process.env.GITHUB_STEP_SUMMARY, summary)
  }
}

module.exports = publish
if (require.main === module) main()
