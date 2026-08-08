#!/bin/sh

set -eu

version=${1:-dev}
output_dir=${2:-dist}

mkdir -p "$output_dir"

for arch in arm64 amd64; do
  output="$output_dir/apidapter_${version}_darwin_${arch}"
  GOOS=darwin GOARCH="$arch" CGO_ENABLED=0 go build \
    -trimpath \
    -ldflags "-s -w -X main.version=$version" \
    -o "$output" \
    ./cmd/apidapter
done

(
  cd "$output_dir"
  shasum -a 256 \
    "apidapter_${version}_darwin_arm64" \
    "apidapter_${version}_darwin_amd64" \
    > "apidapter_${version}_checksums.txt"
)
