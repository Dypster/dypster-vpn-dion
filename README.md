# Dypster VPN (DION)

Личный VPN для себя и близких: CSQTT 2.5 поверх TURN-серверов DION (вместо запрещённых анонимных звонков VK).

- `android/` — приложение для Android (форк VBridge Connector, GPL-3.0, © prodject): свои встречи DION гостем без аккаунта, список встреч, вход в VK/DION необязателен.
- `android/core/cmd/dypster-win/` — клиент для Windows: SOCKS5 127.0.0.1:1080 + системный HTTP-прокси 127.0.0.1:1081, ключ — ссылка csqtt://.
- `wireguard-apple/Sources/WireGuardKitGo` — Go-ядро VBridge (DION, TURN, CSQTT 2.5).
- Сервер: CSQTT 2.5 в Docker (/opt/csqtt25, UDP 46100), ключи выдаёт VK-бот (кнопка «🔑 Ключи VPN»).

Сборка: `build-core-docker.sh` (gomobile aar) → `build-apk.sh` (подпись ключом из окружения).
Исходный код: https://github.com/prodject/VBridge (коммит в UPSTREAM_COMMIT), лицензия GPL-3.0 (LICENSE).
