#!/usr/bin/env bash
# 24 saatlik soak koşusu. Gecelik CI ve sürüm öncesi kapıda çalışır.
set -euo pipefail
cd "$(dirname "$0")/../core"

DURATION="${SOAK_DURATION:-24h}"
MAX_GROWTH="${SOAK_MAX_GROWTH_PCT:-15}"
OUT="${SOAK_OUT:-../soak-raporu.txt}"

# SOAK_DURATION yalnızca "24h" gibi tam saat değil, "90m" ya da "1h30m" gibi
# dakika/saniye içeren birleşik bir Go süresi de olabilir. Bunu toplam
# saniyeye çevirip öyle bir saat (3600s) ekliyoruz; salt "${DURATION%h}"
# ile saat sökme, saat içermeyen değerlerde sözdizimi hatasıyla patlardı.
duration_to_seconds() {
  local d="$1" total=0 matched=0
  if [[ "$d" =~ ([0-9]+)h ]]; then
    total=$(( total + ${BASH_REMATCH[1]} * 3600 )); matched=1
  fi
  if [[ "$d" =~ ([0-9]+)m ]]; then
    total=$(( total + ${BASH_REMATCH[1]} * 60 )); matched=1
  fi
  if [[ "$d" =~ ([0-9]+)s ]]; then
    total=$(( total + ${BASH_REMATCH[1]} )); matched=1
  fi
  if [[ "$matched" -eq 0 || "$total" -eq 0 ]]; then
    echo "geçersiz SOAK_DURATION: '$d' (örnek: 24h, 90m, 1h30m)" >&2
    return 1
  fi
  echo "$total"
}

DURATION_SECONDS="$(duration_to_seconds "$DURATION")" || exit 1
TIMEOUT="$(( DURATION_SECONDS + 3600 ))s"

echo "soak başlıyor: süre=$DURATION üst sınır=%$MAX_GROWTH"
SOAK_DURATION="$DURATION" \
SOAK_MAX_GROWTH_PCT="$MAX_GROWTH" \
  go test -tags soak ./soak/ -v -timeout "$TIMEOUT" 2>&1 | tee "$OUT"

echo "rapor: $OUT"
