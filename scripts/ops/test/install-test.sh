#!/usr/bin/env bash
# Tests scripts/ops/install.sh in a plain Ubuntu container against a throw-away S3 and mail server. Needs Docker; the
# container gets no special rights and no access to Docker itself. Usage: scripts/ops/test/install-test.sh
set -euo pipefail
cd "$(dirname "$0")/../../.."
ROOT=$PWD
net=ds-install-test
cleanup() {
  docker rm -f $net-s3 $net-mail >/dev/null 2>&1 || true
  docker network rm $net >/dev/null 2>&1 || true
  rm -rf "${work:-}"
}
work=$(mktemp -d)
trap cleanup EXIT
cp scripts/ops/install.sh scripts/ops/s3-json.sh infrastructure/deployment/Caddyfile docker-compose.yml "$work/"
git clone -q --bare . "$work/src.git"
docker network create --subnet 172.99.0.0/24 $net >/dev/null
docker run -d --name $net-s3 --network $net --network-alias s3 -e AWS_ACCESS_KEY_ID=testaccess -e "AWS_SECRET_ACCESS_KEY=it's-a-test-secret-123" \
  chrislusf/seaweedfs:4.59 server -s3 -s3.port=9000 -dir=/data >/dev/null
docker run -d --name $net-mail --network $net --network-alias mail axllent/mailpit:v1.35.1 >/dev/null
sleep 10
docker run --rm --network $net --ip 172.99.0.10 -v "$work:/under-test:ro" -v "$work/src.git:/src:ro" \
  -v "$ROOT/scripts/ops/test/install-inside.sh:/test.sh:ro" ubuntu:24.04 bash /test.sh
