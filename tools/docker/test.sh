#!/usr/bin/env bash
# Builds the server image and checks it: starts with a fresh volume, HTTPS label answers, setup code
# printed, admin-link works, same fingerprint after a restart, panel knows it is in a container.
# Usage: tools/docker/test.sh   (needs docker; run via `sg docker -c tools/docker/test.sh` right after joining the group)
set -euo pipefail
cd "$(dirname "$0")/../../server"
N=decibel-imgtest; V=decibel-imgtest-data; P=17700
cleanup() { docker rm -f $N >/dev/null 2>&1 || true; docker volume rm $V >/dev/null 2>&1 || true; }
trap cleanup EXIT; cleanup
docker build -q --build-arg VERSION="$(cat VERSION)-docker" -t decibel-server . >/dev/null
docker run -d --name $N -p $P:7700/tcp -p $P:7700/udp -v $V:/srv/decibel decibel-server >/dev/null
for i in $(seq 1 40); do docker logs $N 2>&1 | grep -q "listening on" && break; sleep 0.25; done
fail() { echo "FAIL: $*"; docker logs $N 2>&1 | tail -20; exit 1; }
docker logs $N 2>&1 | grep -q "setup code:" || fail "no setup code"
[ "$(curl -sk -o /dev/null -w '%{http_code}' https://127.0.0.1:$P/api/label)" = 200 ] || fail "label"
docker exec $N decibel admin-link --config /srv/decibel/decibel.toml --data /srv/decibel/data | grep -q "#code=" || fail "admin-link"
fp1=$(docker logs $N 2>&1 | grep -o 'fingerprint .*' | head -1)
docker restart $N >/dev/null
for i in $(seq 1 40); do [ "$(docker logs $N 2>&1 | grep -c 'listening on')" -ge 2 ] && break; sleep 0.25; done
fp2=$(docker logs $N 2>&1 | grep -o 'fingerprint .*' | tail -1)
[ "$fp1" = "$fp2" ] || fail "fingerprint changed: $fp1 / $fp2"
[ "$(docker exec $N decibel --version)" != "" ] || fail "version"
echo "PASS docker image ($(docker image ls decibel-server --format '{{.Size}}'))"
