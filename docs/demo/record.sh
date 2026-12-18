#!/bin/sh
# Records docs/demo/<name>.gif from <name>.tape in Docker, from a made-up home folder: demo.gif
# for the README, catalogs.gif for docs/kits.md, or both without an argument. Needs only Docker.
set -eu
cd "$(dirname "$0")/../.."
docker build -q -f docs/demo/Dockerfile -t rk-demo . >/dev/null
for name in ${@:-demo catalogs}; do
  docker run --rm -v "$PWD/docs/demo:/vhs" --entrypoint sh rk-demo /opt/rk/render.sh "$name"
  echo "wrote docs/demo/$name.gif"
done
