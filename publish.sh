#!/bin/bash
# Публикация собранного APK: /dl + номер последней версии в панели (приложения предложат обновиться).
set -euo pipefail
P=/opt/dypster-vpn-dion; TOK=$(cat $P/DL_TOKEN)
cp $P/dist/dypster-vpn-dion.apk /var/www/dl/$TOK/DypsterVPN.apk; chmod 644 /var/www/dl/$TOK/DypsterVPN.apk
read VC VN < <(/usr/lib/android-sdk/build-tools/36.0.0/aapt2 dump badging $P/dist/dypster-vpn-dion.apk | sed -nE "s/.*versionCode='([0-9]+)' versionName='([^']+)'.*/\1 \2/p")
docker exec -i vpn-panel python - "$VC" "$VN" "https://control.dypster.ru/dl/$TOK/DypsterVPN.apk" <<'PY'
import sys; sys.path.insert(0, "/app")
from app import dvpn_data as d
with d._lock:
    s = d._load(); s["settings"].update(latest_code=int(sys.argv[1]), latest_version=sys.argv[2], apk_url=sys.argv[3]); d._save(s)
print("panel: latest", sys.argv[2], "code", sys.argv[1])
PY
