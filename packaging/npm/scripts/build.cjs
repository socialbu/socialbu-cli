const assert = require('node:assert/strict')
const { execFileSync } = require('node:child_process')
const { createHash } = require('node:crypto')
const { chmodSync, copyFileSync, mkdirSync, readFileSync, writeFileSync } = require('node:fs')
const { join, resolve } = require('node:path')
const { parseArgs } = require('node:util')
const binaries = require('../bin/socialbu.cjs')
const versionFromTag = require('./check-tag.cjs')

function manifest(version) {
  const repo = 'https://github.com/socialbu/socialbu-cli'
  return {
    name: 'socialbu',
    version,
    description: 'SocialBu CLI for accounts, posts, analytics, and more.',
    bin: { socialbu: 'bin/socialbu.cjs' },
    files: ['bin/'],
    engines: { node: '>=20' },
    homepage: repo + '#readme',
    repository: { type: 'git', url: 'git+' + repo + '.git' },
    bugs: { url: repo + '/issues' },
    license: 'SEE LICENSE IN LICENSE',
    publishConfig: { access: 'public' },
  }
}

function build({ tag, input, output, 'stage-only': stage }) {
  const version = versionFromTag(tag)
  const read = name => readFileSync(join(input, name), 'utf8')
  const checksums = read('checksums.txt')
  const hashes = new Map(checksums.trim().split('\n').map(line => line.split(/\s+/).reverse()))
  const names = Object.values(binaries)
  const pkg = join(output, 'package')
  const dest = stage ? output : join(pkg, 'bin')
  mkdirSync(dest, { recursive: true })

  let artifacts
  if (stage) {
    assert.equal(JSON.parse(read('metadata.json')).version, version)
    artifacts = JSON.parse(read('artifacts.json')).filter(a => a.extra?.ID === 'raw-binaries')
  }
  for (const name of names) {
    let source = join(input, name)
    if (stage) {
      const matches = artifacts.filter(a => a.name === name)
      assert.equal(matches.length, 1, `Expected one release binary for ${name}`)
      source = matches[0].path
    }
    const data = readFileSync(source)
    assert.equal(createHash('sha256').update(data).digest('hex'), hashes.get(name), name)
    writeFileSync(join(dest, name), data)
  }
  if (stage) {
    writeFileSync(join(output, 'checksums.txt'), checksums)
    return
  }

  writeFileSync(join(pkg, 'package.json'), JSON.stringify(manifest(version), null, 2))
  for (const file of ['README.md', 'LICENSE']) copyFileSync(resolve(__dirname, '../../..', file), join(pkg, file))
  copyFileSync(resolve(__dirname, '../bin/socialbu.cjs'), join(dest, 'socialbu.cjs'))
  const files = [...names, 'socialbu.cjs'].map(name => 'bin/' + name)
  const executables = files.filter(file => !file.endsWith('.exe'))
  for (const file of executables) chmodSync(join(pkg, file), 0o755)

  const [pack] = JSON.parse(execFileSync('npm', ['pack', '--json', '--pack-destination', resolve(output)], { cwd: pkg }))
  console.log(`${pack.filename}: ${pack.size} bytes packed, ${pack.unpackedSize} bytes unpacked`)
  const tarball = join(output, pack.filename)
  const listing = execFileSync('tar', ['-tvzf', tarball], { encoding: 'utf8' })
  const entries = listing.trim().split('\n').map(line => line.split(/\s+/))
  const expected = [...files, 'package.json', 'README.md', 'LICENSE'].map(file => 'package/' + file)
  assert.deepEqual(entries.map(row => row.at(-1)).sort(), expected.sort())
  for (const file of executables) {
    assert.equal(entries.find(row => row.at(-1) === 'package/' + file)[0], '-rwxr-xr-x', file)
  }
  const unpacked = join(output, 'unpacked')
  mkdirSync(unpacked, { recursive: true })
  execFileSync('tar', ['-xzf', tarball, '-C', unpacked])
  const cli = resolve(unpacked, 'package/bin/socialbu.cjs')
  assert.equal(execFileSync(cli, ['--version'], { encoding: 'utf8' }).trim(), 'socialbu ' + version)
}

module.exports = { build, manifest }
if (require.main === module) {
  build(parseArgs({ options: {
    tag: { type: 'string' }, input: { type: 'string' }, output: { type: 'string' },
    'stage-only': { type: 'boolean' },
  } }).values)
}
