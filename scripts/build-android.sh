#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../core"

go install golang.org/x/mobile/cmd/gomobile@latest
gomobile init

OUT="../platform/android/app/libs"
mkdir -p "$OUT"

# -ldflags "-s -w": sembol tablosunu at, binary'yi küçült.
gomobile bind \
  -target=android/arm64,android/arm \
  -androidapi 24 \
  -javapkg com.kaandikec \
  -ldflags "-s -w" \
  -o "$OUT/dikeccore.aar" \
  ./dikeccore

echo "AAR yazıldı: $OUT/dikeccore.aar"
ls -lh "$OUT/dikeccore.aar"
