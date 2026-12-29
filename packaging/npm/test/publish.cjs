const assert = require('node:assert/strict')
const { test } = require('node:test')
const publish = require('../scripts/publish.cjs')

function registry({ version = '1.2.3', tags = {}, versions = {}, reads = [], failures = [] } = {}) {
  const calls = []
  const record = { name: 'socialbu', versions, 'dist-tags': tags }
  const request = async () => {
    const result = reads.shift()
    if (result instanceof Error) throw result
    if (typeof result === 'number') return new Response(null, { status: result })
    return Response.json(result || record)
  }
  const run = (command, args) => {
    calls.push([command, ...args])
    const error = failures.shift()
    if (error && !error.lostResponse) throw error
    versions[version] = { version }
    if (error) throw error
  }
  const release = () => publish(version, '/release.tgz', { request, run, wait: async () => {} })
  return { calls, release }
}

test('publishes publicly with provenance and skips a rerun', async () => {
  const { calls, release } = registry()
  assert.equal(await release(), 'published')
  assert.equal(await release(), 'skipped')
  assert.deepEqual(calls, [['npm', 'publish', '/release.tgz', '--access', 'public', '--tag', 'latest',
    '--provenance', '--registry', 'https://registry.npmjs.org']])
})

test('does not republish after a lost response', async () => {
  const lost = Object.assign(new Error('ECONNRESET'), { lostResponse: true })
  const { calls, release } = registry({ failures: [lost] })
  assert.equal(await release(), 'skipped')
  assert.equal(calls.length, 1)
})

test('retries transient registry and publish failures and waits for visibility', async () => {
  const stale = { name: 'socialbu', versions: {}, 'dist-tags': {} }
  const { release } = registry({
    reads: [429, 503, new Error('network'), stale, stale, stale],
    failures: [new Error('E503')],
  })
  assert.equal(await release(), 'published')
})

test('stops on authorization failure or invalid registry data', async () => {
  for (const response of [404, 403, {}, { name: 'socialbu', versions: [], 'dist-tags': {} }]) {
    const { release, calls } = registry({ reads: [response] })
    await assert.rejects(release)
    assert.deepEqual(calls, [])
  }
  const { release } = registry({ failures: [new Error('E403')] })
  await assert.rejects(release, /E403/)
})

test('selects dist-tags by SemVer precedence', async () => {
  for (const [version, tags, expected] of [
    ['1.0.0-rc.10', { next: '1.0.0-rc.2' }, 'next'],
    ['1.0.0-rc.2', { next: '1.0.0-rc.10' }, 'previous'],
    ['1.0.0-beta', { next: '1.0.0-beta.1' }, 'previous'],
    ['1.0.0-1', { next: '1.0.0-beta' }, 'previous'],
    ['1.0.0-rc', { next: '1.0.0' }, 'previous'],
    ['1.2.0', { latest: '1.10.0' }, 'previous'],
    ['2.0.0', { latest: '1.10.0' }, 'latest'],
  ]) {
    const { calls, release } = registry({ version, tags })
    await release()
    const [args] = calls
    assert.equal(args[args.indexOf('--tag') + 1], expected)
  }
})
