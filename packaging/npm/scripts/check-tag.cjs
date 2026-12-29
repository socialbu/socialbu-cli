const number = '0|[1-9][0-9]*'
const identifier = `(?:${number}|[0-9]*[a-zA-Z-][a-zA-Z0-9-]*)`
const tagPattern = new RegExp(`^v(?:${number})[.](?:${number})[.](?:${number})(?:-${identifier}(?:[.]${identifier})*)?$`)

function versionFromTag(tag) {
  if (!tagPattern.test(tag)) throw new Error(`Invalid release tag: ${tag}`)
  return tag.slice(1)
}

module.exports = versionFromTag
if (require.main === module) versionFromTag(process.argv[2])
