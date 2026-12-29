#!/usr/bin/env node
const { spawnSync } = require('node:child_process')
const { chmodSync } = require('node:fs')
const { constants } = require('node:os')
const { join } = require('node:path')

const binaries = {
  'darwin/x64': 'socialbu_darwin_amd64',
  'darwin/arm64': 'socialbu_darwin_arm64',
  'linux/x64': 'socialbu_linux_amd64',
  'linux/arm64': 'socialbu_linux_arm64',
  'win32/x64': 'socialbu_windows_amd64.exe',
  'win32/arm64': 'socialbu_windows_arm64.exe',
}

module.exports = binaries

if (require.main === module) {
  const platform = process.platform + '/' + process.arch
  if (!binaries[platform]) {
    console.error(`socialbu: unsupported platform ${platform}. Supported platforms: macOS, Linux and Windows on x64 and arm64.`)
    process.exit(1)
  }

  const binary = join(__dirname, binaries[platform])
  const run = () => spawnSync(binary, process.argv.slice(2), { stdio: 'inherit', shell: false })
  try {
    let child = run()
    if (child.error?.code === 'EACCES' && process.platform !== 'win32') {
      chmodSync(binary, 0o755)
      child = run()
    }
    if (child.error) throw child.error
    process.exit(child.signal ? 128 + constants.signals[child.signal] : child.status)
  } catch (error) {
    console.error(`socialbu: ${error.message}. Reinstall socialbu or see https://github.com/socialbu/socialbu-cli#install`)
    process.exit(1)
  }
}
