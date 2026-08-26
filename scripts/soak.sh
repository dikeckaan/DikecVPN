#!/usr/bin/env bash
# 24 saatlik soak koşusu. Gecelik CI ve sürüm öncesi kapıda çalışır.
set -euo pipefail
cd "$(dirname "$0")/../core"

DURATION="${SOAK_DURATION:-24h}"
MAX_GROWTH="${SOAK_MAX_GROWTH_PCT:-15}"
OUT="${SOAK_OUT:-../soak-raporu.txt}"

# Go test zaman aşımı, soak süresinden bir saat uzun olmalı.
TIMEOUT="$(( ${DURATION%h} + 1 ))h"

echo "soak başlıyor: süre=$DURATION üst sınır=%$MAX_GROWTH"
SOAK_DURATION="$DURATION" \
SOAK_MAX_GROWTH_PCT="$MAX_GROWTH" \
  go test -tags soak ./soak/ -v -timeout "$TIMEOUT" 2>&1 | tee "$OUT"

echo "rapor: $OUT"
