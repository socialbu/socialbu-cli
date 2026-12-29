set -euo pipefail
version=${1#v}
registry=http://127.0.0.1:4873
work="$RUNNER_TEMP/npm test"
mkdir -p "$work"
cat > "$work/verdaccio.yaml" <<'YAML'
storage: ./storage
max_body_size: 100mb
packages:
  socialbu:
    access: $all
    publish: $all
YAML
node "$RUNNER_TEMP/registry/node_modules/verdaccio/bin/verdaccio" --config "$work/verdaccio.yaml" --listen 127.0.0.1:4873 &
server=$!
trap 'kill "$server"' EXIT
curl --retry 10 --retry-connrefused --retry-delay 1 -fsS "$registry/-/ping"

export npm_config_registry=$registry npm_config_cache="$work/cache" npm_config_audit=false npm_config_update_notifier=false
echo '//127.0.0.1:4873/:_authToken=local-test' > "$work/.npmrc"
npm publish "$2" --registry "$registry" --userconfig "$work/.npmrc" --tag latest
native=$(node -p 'require("./packaging/npm/bin/socialbu.cjs")[process.platform + "/" + process.arch]')
cd "$work"
echo '{}' > package.json
npx --yes --ignore-scripts --registry "$registry" "socialbu@$version" --help
npm install --ignore-scripts socialbu
npm install --ignore-scripts --global --prefix "$work/global" socialbu

kill "$server"
trap - EXIT
export npm_config_offline=true
cli=./node_modules/.bin/socialbu
binary=node_modules/socialbu/bin/$native
if [[ $RUNNER_OS != Windows ]]; then test -x "$binary"; fi
"$cli" --version | grep -Fx "socialbu $version"
"$cli" version | grep -Fx "socialbu $version"
if [[ $RUNNER_OS == Windows ]]; then
  ./global/socialbu --version | grep -Fx "socialbu $version"
else
  ./global/bin/socialbu --version | grep -Fx "socialbu $version"
  chmod -x "$binary"
  "$cli" --version | grep -Fx "socialbu $version"
  test -x "$binary"
fi
