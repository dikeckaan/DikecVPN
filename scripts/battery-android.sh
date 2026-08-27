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

# Betik burada set -e altında herhangi bir noktada (ör. 8 saatlik uyku
# sırasında adb bağlantısının kopması) başarısız olursa, cihaz "unplug"
# durumunda sahte bir pil yüzdesi bildirmeye devam eder. EXIT/INT/TERM
# tuzağı, çıkış nedeni ne olursa olsun cihazı normale döndürür. Cihaz
# koparsa trap'in kendisi patlamasın diye her adım `|| true` ile korunur.
cleanup() {
  if command -v adb >/dev/null 2>&1 && adb get-state >/dev/null 2>&1; then
    adb shell dumpsys battery reset >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT INT TERM

start_level="$(adb shell dumpsys battery | awk '/level:/ {print $2}')"
echo "başlangıç pil seviyesi: %$start_level"

adb shell dumpsys batterystats --reset >/dev/null
adb shell input keyevent KEYCODE_SLEEP   # ekranı kapat

echo "$HOURS saat boyunca boşta bekleniyor..."
sleep "$(( HOURS * 3600 ))"

end_level="$(adb shell dumpsys battery | awk '/level:/ {print $2}')"
drop="$(( start_level - end_level ))"
per_hour="$(echo "scale=2; $drop / $HOURS" | bc)"

batterystats_dump="$(adb shell dumpsys batterystats --charged "$PKG")"

# Radyo uyanması sayısını "Wakeup alarms:" bölümünden çıkar: başlığın
# ardından gelen, başlıktan daha girintili satırları topla ve içlerindeki
# tamsayıları topla. dumpsys batterystats'in metin biçimi Android sürümleri
# ve OEM'ler arasında değişebildiği için bu bir en-iyi-çaba ayrıştırmasıdır;
# hiçbir sayı bulunamazsa kapı BAŞARISIZ sayılır (sessizce GEÇTİ denmez).
wakeup_block="$(printf '%s\n' "$batterystats_dump" | awk '
  BEGIN { insec = 0; hdrindent = -1 }
  tolower($0) ~ /wakeup alarms:/ {
    insec = 1
    line = $0
    sub(/[^ \t].*/, "", line)
    hdrindent = length(line)
    next
  }
  insec == 1 {
    if ($0 ~ /^[[:space:]]*$/) { insec = 0; next }
    cur = $0
    sub(/[^ \t].*/, "", cur)
    curindent = length(cur)
    if (curindent <= hdrindent) { insec = 0; next }
    print
  }
')"
wakeup_count=""
if [[ -n "$wakeup_block" ]]; then
  wakeup_count="$(printf '%s\n' "$wakeup_block" | grep -oE '[0-9]+' | awk '{s+=$1} END {if (NR>0) print s}')"
fi

{
  echo "=== DikecVPN pil raporu ==="
  echo "süre: ${HOURS}s"
  echo "pil düşüşü: %$drop (saatlik %$per_hour)"
  echo
  echo "--- uyanma alarmları (Wakeup alarms bölümü, ham) ---"
  printf '%s\n' "$batterystats_dump" | grep -iE "wakeup|wake lock" || true
} | tee "$OUT"

# Kabul kapısı 1/2: saatlik pil tüketimi %1'i aşarsa başarısız.
drain_failed=0
if (( $(echo "$per_hour > 1.0" | bc -l) )); then
  echo "BAŞARISIZ (pil tüketimi): saatlik %$per_hour, üst sınır %1"
  drain_failed=1
else
  echo "GEÇTİ (pil tüketimi): saatlik %$per_hour"
fi

# Kabul kapısı 2/2: saatte 3'ten az radyo uyanması. Sayı çıkarılamadıysa
# kapı geçmiş SAYILMAZ — elle doğrulama gerektiğini açıkça bildir.
wakeup_failed=0
if [[ -z "$wakeup_count" ]]; then
  echo "BAŞARISIZ (radyo uyanması): radyo uyanma sayısı çıkarılamadı — elle doğrulanmalı"
  wakeup_failed=1
else
  wakeups_per_hour="$(echo "scale=2; $wakeup_count / $HOURS" | bc)"
  echo "radyo uyanması: toplam=$wakeup_count saatlik=$wakeups_per_hour"
  if (( $(echo "$wakeups_per_hour >= 3.0" | bc -l) )); then
    echo "BAŞARISIZ (radyo uyanması): saatlik $wakeups_per_hour, üst sınır <3"
    wakeup_failed=1
  else
    echo "GEÇTİ (radyo uyanması): saatlik $wakeups_per_hour"
  fi
fi

if (( drain_failed || wakeup_failed )); then
  echo "SONUÇ: BAŞARISIZ"
  exit 1
fi
echo "SONUÇ: GEÇTİ"
