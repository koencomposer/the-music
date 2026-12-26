#!/bin/bash
# make.sh page                 a new screen into publish/ (push it and every speaker offers it)
# make.sh installer <STR dir>  the speaker program and the Windows installer, for changes to the program itself
# Needs FONT (Inter latin-wght woff2) and ICONS (lucide-static icons folder).
set -e
cd "$(dirname "$0")"; H=$PWD; V=${VERSION:-$(date -u +%Y-%m-%d-%H%M)}
NEEDS=1 # raise together with musicLevel in music_update.go
node build.mjs "$FONT" "$ICONS" "$V" "${SOURCE:=https://raw.githubusercontent.com/koencomposer/the-music/main/publish/}"
if [ "$1" = page ]; then
  mkdir -p publish/pages
  gzip -9nc dist/index.html > "publish/pages/$V.html.gz"
  echo "{\"version\":\"$V\",\"needs\":$NEEDS}" > publish/version.json
else
  gzip -9nc dist/index.html > "$2/internal/webui/assets/music/index.html.gz"
  T=$(date -u +%Y-%m-%d-%H%M); echo "$T" > installer/build.txt
  (cd "$2" && GOOS=linux GOARCH=arm GOARM=5 CGO_ENABLED=0 GOEXPERIMENT=nojsonv2 go build -trimpath -ldflags="-s -w -X main.version=v1.23.0 -X main.buildStamp=$T" -o "$H/installer/speaker.bin" ./cmd/agent)
  (cd installer && GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o ../dist/TheMusicInstaller.exe .)
fi
