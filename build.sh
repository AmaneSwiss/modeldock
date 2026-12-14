#!/bin/sh
set -e
mkdir -p dist
for target in linux/amd64 linux/arm64 darwin/arm64 darwin/amd64 windows/amd64 windows/arm64; do
  ext=''
  if [ "${target%/*}" = "windows" ]; then ext=.exe; fi
  CGO_ENABLED=0 GOOS=${target%/*} GOARCH=${target#*/} go build -buildvcs=false -trimpath -ldflags="-s -w" -o "dist/modeldock-${target%/*}-${target#*/}$ext" .
  echo "$target OK"
done
(cd dist && sha256sum modeldock-* > SHA256SUMS)
