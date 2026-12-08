#!/bin/bash
# Сборка APK Dypster VPN (DION), подпись ключом Dypster VPN. Пароли из keystore.properties, в лог не пишутся.
set -euo pipefail
K=/opt/dypster-vpn/android/keystore.properties
export ANDROID_HOME=/usr/lib/android-sdk
export ANDROID_KEYSTORE_PATH=/opt/dypster-vpn/android/$(grep '^storeFile=' $K | cut -d= -f2-)
export ANDROID_KEYSTORE_PASSWORD=$(grep '^storePassword=' $K | cut -d= -f2-)
export ANDROID_KEY_ALIAS=$(grep '^keyAlias=' $K | cut -d= -f2-)
export ANDROID_KEY_PASSWORD=$(grep '^keyPassword=' $K | cut -d= -f2-)
cd /opt/dypster-vpn-dion/android
./gradlew --no-daemon -Dorg.gradle.jvmargs=-Xmx2g -PappBuild=10 assembleRelease
mkdir -p /opt/dypster-vpn-dion/dist
cp app/build/outputs/apk/release/app-release.apk /opt/dypster-vpn-dion/dist/dypster-vpn-dion.apk
ls -lh /opt/dypster-vpn-dion/dist/
