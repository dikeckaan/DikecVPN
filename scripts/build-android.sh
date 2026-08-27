#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../core"

# @latest yerine core/go.mod'da zaten çözümlenmiş olan golang.org/x/mobile
# sürümüne sabitlendi (spec Bölüm 9: bağımlılıklar pinlenir, yükseltmeler
# kapıdan geçirilir). @latest, AAR'ı derleyen makineye ve güne göre farklı
# bir gomobile sürümü çeker — reprodüklenebilir olmayan bir çıktı üretir.
# Sürümü güncellerken önce core/go.mod'daki golang.org/x/mobile satırını
# güncelleyip burayı ona göre eşitleyin.
GOMOBILE_VERSION="v0.0.0-20260821190718-4776eadac327"
go install "golang.org/x/mobile/cmd/gomobile@${GOMOBILE_VERSION}"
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
