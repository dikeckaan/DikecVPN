#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../core"

go install golang.org/x/mobile/cmd/gomobile@latest
gomobile init

OUT="../platform/ios/Frameworks"
mkdir -p "$OUT"

gomobile bind \
  -target=ios,iossimulator \
  -ldflags "-s -w" \
  -o "$OUT/Dikeccore.xcframework" \
  ./dikeccore

echo "xcframework yazıldı: $OUT/Dikeccore.xcframework"
du -sh "$OUT/Dikeccore.xcframework"
