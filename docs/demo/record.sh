#!/bin/sh
# Records docs/demo/demo.gif in Docker, from a made-up home folder. Needs only Docker.
set -eu
cd "$(dirname "$0")/../.."
docker build -q -f docs/demo/Dockerfile -t rk-demo . >/dev/null
docker run --rm -v "$PWD/docs/demo:/vhs" --entrypoint sh rk-demo /opt/rk/render.sh
echo "wrote docs/demo/demo.gif"
