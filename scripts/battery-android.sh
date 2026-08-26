#!/usr/bin/env bash
# Spec Bölüm 6 kabul kriteri: bağlı ama boşta, ekran kapalı, 8 saat →
# saatlik tüketim %1'in altında, saatte 3'ten az radyo uyanması.
set -euo pipefail

PKG="com.kaandikec.dikecvpn"
HOURS="${BATTERY_HOURS:-8}"
OUT="${BATTERY_OUT:-pil-raporu.txt}"

command -v adb >/dev/null || { echo "adb bulunamadı"; exit 1; }
adb get-state >/dev/null || { echo "cihaz bağlı değil"; exit 1; }

echo "hazırlık: şarj kablosu üzerinden ölçüm yapılamaz, USB şarjı devre dışı bırakılıyor"
adb shell dumpsys battery unplug

start_level="$(adb shell dumpsys battery | awk '/level:/ {print $2}')"
echo "başlangıç pil seviyesi: %$start_level"

adb shell dumpsys batterystats --reset >/dev/null
adb shell input keyevent KEYCODE_SLEEP   # ekranı kapat

echo "$HOURS saat boyunca boşta bekleniyor..."
sleep "$(( HOURS * 3600 ))"

end_level="$(adb shell dumpsys battery | awk '/level:/ {print $2}')"
drop="$(( start_level - end_level ))"
per_hour="$(echo "scale=2; $drop / $HOURS" | bc)"

{
  echo "=== DikecVPN pil raporu ==="
  echo "süre: ${HOURS}s"
  echo "pil düşüşü: %$drop (saatlik %$per_hour)"
  echo
  echo "--- uyanma alarmları ---"
  adb shell dumpsys batterystats --charged "$PKG" | grep -iE "wakeup|wake lock" || true
} | tee "$OUT"

adb shell dumpsys battery reset

# Kabul kapısı: saatlik tüketim %1'i aşarsa başarısız.
if (( $(echo "$per_hour > 1.0" | bc -l) )); then
  echo "BAŞARISIZ: saatlik pil tüketimi %$per_hour, üst sınır %1"
  exit 1
fi
echo "GEÇTİ: saatlik pil tüketimi %$per_hour"
