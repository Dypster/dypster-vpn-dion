package com.prodject.vbridge.android

import android.content.Context
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.os.Build
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL
import java.security.MessageDigest

/**
 * Dypster: отметка приложения на сервере. Сообщает имя устройства, получает IP выхода, срок ключа,
 * свежий список встреч DION, объявление и номер новой версии. Сначала напрямую; если не вышло
 * (белые списки на мобильном) и VPN поднят — пробуем через сеть VPN.
 */
internal object Hello {
    private const val URL_HELLO = "https://control.dypster.ru/dvpn/api/hello"

    fun keyHash(password: String): String =
        MessageDigest.getInstance("SHA-256").digest(password.toByteArray()).joinToString("") { "%02x".format(it) }.take(24)

    fun deviceName(store: ClientStore): String = store.text("deviceName").ifBlank { Build.MODEL ?: "Телефон" }

    /** Блокирующий вызов, звать не из главного потока. null — сервер недоступен. */
    fun ping(context: Context, profile: ClientProfile): HelloInfo? = runCatching {
        if (profile.password.isBlank()) { ConnectorState.hello.value = null; return null } // ключи VLESS/Hysteria2 — без отметки
        val store = ClientStore(context)
        val body = JSONObject()
            .put("k", keyHash(profile.password)).put("d", store.deviceId()).put("n", deviceName(store))
            .put("m", "${Build.MANUFACTURER} ${Build.MODEL}").put("v", BuildConfig.VERSION_NAME).toString()
        val raw = post(null, body) ?: vpnNetwork(context)?.let { post(it, body) } ?: return null
        val j = JSONObject(raw)
        if (!j.optBoolean("ok")) return null
        val rooms = j.optJSONArray("rooms")?.let { a -> (0 until a.length()).map { a.optString(it) } }?.filter { it.contains("dion") } ?: emptyList()
        if (rooms.isNotEmpty()) store.updateRooms(profile.id, rooms)
        HelloInfo(
            exit = j.optString("exit"), country = j.optString("country"), expires = j.optLong("expires"),
            announce = j.optString("announce"), latestVersion = j.optString("latest_version"),
            latestCode = j.optInt("latest_code"), apkUrl = j.optString("apk_url"),
            limitExceeded = j.optBoolean("limit_exceeded"), maxDevices = j.optInt("max_devices"),
        ).also { ConnectorState.hello.value = it }
    }.getOrNull()

    private fun vpnNetwork(context: Context): Network? {
        val cm = context.getSystemService(ConnectivityManager::class.java) ?: return null
        @Suppress("DEPRECATION")
        return cm.allNetworks.firstOrNull { cm.getNetworkCapabilities(it)?.hasTransport(NetworkCapabilities.TRANSPORT_VPN) == true }
    }

    /** POST на сервер напрямую (network == null) или через указанную сеть. null — не вышло. */
    private fun post(network: Network?, body: String): String? = runCatching {
        val url = URL(URL_HELLO)
        val c = ((network?.openConnection(url) ?: url.openConnection()) as HttpURLConnection).apply {
            requestMethod = "POST"; connectTimeout = 6000; readTimeout = 8000; doOutput = true
            setRequestProperty("Content-Type", "application/json")
        }
        try {
            c.outputStream.use { it.write(body.toByteArray()) }
            if (c.responseCode != 200) null else c.inputStream.bufferedReader().use { it.readText().take(65536) }
        } finally { c.disconnect() }
    }.onFailure { if (network != null) ConnectorState.log("Связь с сервером через VPN: ${it.javaClass.simpleName}") }.getOrNull()
}
