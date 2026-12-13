#!/bin/sh
# Cross-compiles release archives into dist/. Usage: ./build.sh 1.0.0
set -eu
VERSION="${1:?version}"
rm -rf dist && mkdir -p dist
for target in windows/amd64 windows/arm64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do
  os="${target%/*}"; arch="${target#*/}"
  name="cmdaim_${os}_${arch}"
  exe=cmdaim; [ "$os" = windows ] && exe=cmdaim.exe
  mkdir -p "dist/$name"
  GOOS="$os" GOARCH="$arch" CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X main.version=$VERSION" -o "dist/$name/$exe" .
  cp LICENSE README.md "dist/$name/"
  if [ "$os" = windows ]; then
    (cd "dist/$name" && zip -q -9 "../$name.zip" ./*)
  else
    tar -czf "dist/$name.tar.gz" -C "dist/$name" .
  fi
  rm -rf "dist/$name"
done
(cd dist && sha256sum ./*.zip ./*.tar.gz | sed 's| \./| |' > checksums.txt)
ls -la dist
