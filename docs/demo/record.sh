#!/bin/sh
# Records docs/demo/demo.gif in Docker, from a made-up home folder. Needs only Docker.
set -eu
cd "$(dirname "$0")/../.."
docker build -q -f docs/demo/Dockerfile -t rk-demo . >/dev/null
docker run --rm -v "$PWD/docs/demo:/vhs" rk-demo "${1:-demo.tape}"
echo "wrote docs/demo/demo.gif"
