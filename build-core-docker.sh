#!/bin/bash
# Сборка Go-ядра (gomobile aar) в Docker; SDK/NDK берутся с хоста read-only.
set -euo pipefail
P=/opt/dypster-vpn-dion
docker run --rm --memory 3g -v $P:/work -v /usr/lib/android-sdk:/sdk:ro -v dypster-dion-gocache:/root/go \
  -e ANDROID_HOME=/sdk -e ANDROID_NDK_HOME=/sdk/ndk/27.2.12479018 golang:1.26-bookworm bash -c '
  set -e
  apt-get -qq update >/dev/null && apt-get -qq install -y openjdk-17-jdk-headless >/dev/null && javac -version
  cd /work/android && sed -i "s/-javapkg=com.prodject.vbridge.core/-javapkg=com.prodject.vbridge.core/" scripts/build-core.sh
  GO_BIN=$(command -v go) bash scripts/build-core.sh
  chown -R '"$(id -u):$(id -g)"' /work/android/app/libs /work/android/build 2>/dev/null || true'
ls -lh $P/android/app/libs/
