const assert = require('node:assert/strict')
const { createHash } = require('node:crypto')
const { mkdtempSync, rmSync, writeFileSync } = require('node:fs')
const { tmpdir } = require('node:os')
const { join } = require('node:path')
const { test } = require('node:test')
const binaries = require('../bin/socialbu.cjs')
const { build, manifest } = require('../scripts/build.cjs')
const versionFromTag = require('../scripts/check-tag.cjs')

test('release tags supply the manifest version', () => {
  for (const tag of ['v0.0.0', 'v1.20.3', 'v1.2.3-rc.0', 'v1.0.0-01a.beta-1']) {
    const pkg = manifest(versionFromTag(tag))
    assert.equal(pkg.version, tag.slice(1))
    assert.equal(pkg.name, 'socialbu')
    assert.equal(pkg.bin.socialbu, 'bin/socialbu.cjs')
  }
  for (const tag of ['1.0.0', 'v1', 'v1.2', 'v01.2.3', 'v1.02.3', 'v1.2.03', 'v1.0.0-01',
    'v1.0.0-', 'v1.0.0-a..b', 'v1.0.0-rc_1', 'v1.0.0+build', 'v1.0.0-rc.1+build']) {
    assert.throws(() => versionFromTag(tag), tag)
  }
})

test('rejects mismatched release metadata, missing or duplicate binaries and tampering', t => {
  const input = mkdtempSync(join(tmpdir(), 'release-'))
  t.after(() => rmSync(input, { recursive: true, force: true }))
  const output = join(input, 'stage')
  const write = (file, data) => writeFileSync(join(input, file), data)
  const names = Object.values(binaries)
  const artifacts = names.map(name => ({ name, path: join(input, name), extra: { ID: 'raw-binaries' } }))
  for (const name of names) write(name, name)
  write('checksums.txt', names.map(name => createHash('sha256').update(name).digest('hex') + '  ' + name).join('\n'))
  write('metadata.json', JSON.stringify({ version: '1.2.3' }))
  const stage = (items, tag = 'v1.2.3') => {
    write('artifacts.json', JSON.stringify(items))
    build({ tag, input, output, 'stage-only': true })
  }
  assert.throws(() => stage(artifacts, 'v1.2.4'))
  assert.throws(() => stage(artifacts.slice(1)))
  assert.throws(() => stage([...artifacts, artifacts[0]]))
  stage(artifacts)
  write(names[0], 'corrupt')
  assert.throws(() => stage(artifacts))
  writeFileSync(join(output, names[0]), 'corrupt')
  assert.throws(() => build({ tag: 'v1.2.3', input: output, output: join(input, 'pkg') }), { code: 'ERR_ASSERTION' })
})
