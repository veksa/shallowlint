#!/usr/bin/env bash
# Builds the shallowlint binary for every supported platform into the folder given (default dist/bin/), with SHA256SUMS.
# Pure Go (CGO_ENABLED=0), so one machine builds them all.
set -euo pipefail

out="${1:-dist/bin}"
mkdir -p "$out"

targets=(
  linux/amd64
  linux/arm64
  darwin/amd64
  darwin/arm64
  windows/amd64
  windows/arm64
)

for target in "${targets[@]}"; do
  goos="${target%/*}"
  goarch="${target#*/}"
  name="shallowlint-$goos-$goarch"
  if [ "$goos" = windows ]; then name="$name.exe"; fi
  echo "building $name"
  CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" go build -trimpath -ldflags='-s -w -X main.channel=release' -o "$out/$name" ./cmd/shallowlint
done

cd "$out"
if command -v sha256sum >/dev/null; then
  sha256sum shallowlint-* > SHA256SUMS
else
  shasum -a 256 shallowlint-* > SHA256SUMS
fi
cat SHA256SUMS
