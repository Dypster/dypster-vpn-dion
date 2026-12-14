#!/bin/bash
# Публикация установщика Windows: постоянная ссылка в /dl + версия в панели (клиенты увидят «Вышла новая версия»).
set -euo pipefail
P=/opt/dypster-vpn-dion; TOK=$(cat $P/DL_TOKEN)
VERSION=$(grep -oP 'const appVersion = "\K[^"]+' $P/android/core/cmd/dypster-desktop/main.go)
cp $P/windows/dist/DypsterVPN-Setup.exe /var/www/dl/$TOK/DypsterVPN-Setup.exe; chmod 644 /var/www/dl/$TOK/DypsterVPN-Setup.exe
docker exec -i vpn-panel python - "$VERSION" "https://control.dypster.ru/dl/$TOK/DypsterVPN-Setup.exe" <<'PY'
import sys; sys.path.insert(0, "/panel")
from app import dvpn_data as d
with d._lock:
    s = d._load(); s["settings"].update(win_version=sys.argv[1], win_url=sys.argv[2]); d._save(s)
print("panel: windows", sys.argv[1])
PY
