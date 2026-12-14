#!/bin/bash
# Сборка Dypster VPN для Windows: exe (Go, sing-box, WebView2) + установщик NSIS → windows/dist/DypsterVPN-Setup.exe
set -euo pipefail
P=/opt/dypster-vpn-dion; W=$P/windows
VERSION=$(grep -oP 'const appVersion = "\K[^"]+' $P/android/core/cmd/dypster-desktop/main.go)
mkdir -p $W/dist
# версия в ресурсах exe
python3 - "$P/android/core/cmd/dypster-desktop/winres/winres.json" "$VERSION" <<'PY'
import json, sys
p, v = sys.argv[1], sys.argv[2]
d = json.load(open(p))
m = d["RT_MANIFEST"]["#1"]["0409"]; m["identity"]["version"] = v + ".0.0"
r = d["RT_VERSION"]["#1"]["0000"]; r["fixed"]["file_version"] = r["fixed"]["product_version"] = v + ".0.0"
r["info"]["0409"]["ProductVersion"] = r["info"]["0409"]["FileVersion"] = v
json.dump(d, open(p, "w"), ensure_ascii=False, indent=2)
PY
docker run --rm --memory 3g -v $P:/work -v dypster-dion-gocache:/go/pkg golang:1.26-bookworm bash -c 'set -e
  go install github.com/tc-hib/go-winres@latest >/dev/null 2>&1
  cd /work/android/core/cmd/dypster-desktop
  /go/bin/go-winres make --in winres/winres.json --arch amd64 --out rsrc
  cd /work/android/core
  GOOS=windows GOARCH=amd64 go build -trimpath -tags with_gvisor,with_quic,with_utls -ldflags "-s -w -H windowsgui -checklinkname=0" -o /work/windows/dist/DypsterVPN.exe ./cmd/dypster-desktop'
convert $P/android/core/cmd/dypster-desktop/winres/icon.png -define icon:auto-resize=256,64,48,32,16 $W/icon.ico
cp $P/LICENSE $W/LICENSE.txt
docker run --rm -v $W:/w -w /w debian:bookworm-slim bash -c "apt-get -qq update >/dev/null && apt-get -qq install -y nsis >/dev/null 2>&1 && makensis -V2 -DVERSION=$VERSION installer.nsi"
ls -lh $W/dist/
