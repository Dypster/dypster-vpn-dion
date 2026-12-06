package com.prodject.vbridge.android

import android.content.Context
import android.os.Build
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL
import java.security.MessageDigest

/**
 * Dypster: отметка приложения на сервере. Сообщает имя устройства, получает IP выхода, срок ключа,
 * свежий список встреч DION, объявление и номер новой версии. Идёт напрямую (не через туннель),
 * поэтому при белых списках может не пройти — тогда просто пробуем позже.
 */
internal object Hello {
    private const val URL_HELLO = "https://control.dypster.ru/dvpn/api/hello"

    fun keyHash(password: String): String =
        MessageDigest.getInstance("SHA-256").digest(password.toByteArray()).joinToString("") { "%02x".format(it) }.take(24)

    fun deviceName(store: ClientStore): String = store.text("deviceName").ifBlank { Build.MODEL ?: "Телефон" }

    /** Блокирующий вызов, звать не из главного потока. null — сервер недоступен. */
    fun ping(context: Context, profile: ClientProfile): HelloInfo? = runCatching {
        if (profile.password.isBlank()) return null
        val store = ClientStore(context)
        val body = JSONObject()
            .put("k", keyHash(profile.password)).put("d", store.deviceId()).put("n", deviceName(store))
            .put("m", "${Build.MANUFACTURER} ${Build.MODEL}").put("v", BuildConfig.VERSION_NAME).toString()
        val c = (URL(URL_HELLO).openConnection() as HttpURLConnection).apply {
            requestMethod = "POST"; connectTimeout = 8000; readTimeout = 8000; doOutput = true
            setRequestProperty("Content-Type", "application/json")
        }
        try {
            c.outputStream.use { it.write(body.toByteArray()) }
            if (c.responseCode != 200) return null
            val j = JSONObject(c.inputStream.bufferedReader().use { it.readText().take(65536) })
            if (!j.optBoolean("ok")) return null
            val rooms = j.optJSONArray("rooms")?.let { a -> (0 until a.length()).map { a.optString(it) } }?.filter { it.contains("dion") } ?: emptyList()
            if (rooms.isNotEmpty()) store.updateRooms(profile.id, rooms)
            HelloInfo(
                exit = j.optString("exit"), country = j.optString("country"), expires = j.optLong("expires"),
                announce = j.optString("announce"), latestVersion = j.optString("latest_version"),
                latestCode = j.optInt("latest_code"), apkUrl = j.optString("apk_url"),
                limitExceeded = j.optBoolean("limit_exceeded"), maxDevices = j.optInt("max_devices"),
            ).also { ConnectorState.hello.value = it }
        } finally { c.disconnect() }
    }.getOrNull()
}
