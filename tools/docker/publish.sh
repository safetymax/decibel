#!/usr/bin/env bash
# Pushes the server image (amd64 + arm64) to ghcr.io as :<version> and :latest, and makes sure the
# package is public. Called by tools/release-server.sh --publish (Max OK'd ghcr.io on 2026-11-26).
# Needs: docker (buildx) and gh with the write:packages scope.
set -euo pipefail
cd "$(dirname "$0")/../../server"
VER=${1:?version}
IMG=ghcr.io/safetymax/decibel-server
gh auth token | docker login ghcr.io -u safetymax --password-stdin >/dev/null
docker buildx inspect decibel >/dev/null 2>&1 || docker buildx create --name decibel --driver docker-container >/dev/null
docker buildx build --builder decibel --platform linux/amd64,linux/arm64 --build-arg VERSION="$VER" \
  --label org.opencontainers.image.source=https://github.com/safetymax/decibel-releases \
  --label org.opencontainers.image.description="Decibel Server: self-hosted chat and voice" \
  --label org.opencontainers.image.licenses=AGPL-3.0-only \
  -t "$IMG:$VER" -t "$IMG:latest" --push .
echo "Pushed $IMG:$VER and :latest"
