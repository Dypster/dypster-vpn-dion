package com.prodject.vbridge.android

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import org.json.JSONArray
import org.json.JSONObject
import java.security.KeyStore
import java.util.UUID
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

internal data class ClientProfile(val id: String, val config: String) {
    private val json get() = JSONObject(config)
    val name get() = json.optString("name", "Мой клиент")
    val host get() = json.optString("host")
    val port get() = json.optInt("port")
    val mode get() = json.optString("mode", "csqtt").uppercase()
    val usesDION get() = json.optBoolean("useDION")
    val workers get() = json.optInt("workers", 20)
    val endpoint get() = if (host.contains(':')) "[$host]:$port" else "$host:$port"
    fun withId() = JSONObject(config).put("id", id)
    val password get() = json.optString("password")
    val expires get() = json.optLong("expires", 0L) // Dypster: срок ключа (unix), 0 — неизвестен
}

/** Profile secrets, VK cookies and DION account tokens are encrypted with an
 * Android Keystore key. Nothing is written to external storage or backup. */
internal class ClientStore(context: Context) {
    private val preferences = context.getSharedPreferences("connector-private", Context.MODE_PRIVATE)
    private val alias = "vbridge.connector.profiles.v1"
    private fun key(): SecretKey {
        val store = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (store.getKey(alias, null) as? SecretKey)?.let { return it }
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore").run {
            init(KeyGenParameterSpec.Builder(alias, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM).setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).build())
            generateKey()
        }
    }
    @Synchronized private fun read(): JSONObject {
        val encoded = preferences.getString("vault", null) ?: return JSONObject()
        val blob = Base64.decode(encoded, Base64.NO_WRAP)
        require(blob.size >= 28) { "Повреждено хранилище клиентов" }
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(128, blob.copyOfRange(0, 12)))
        return JSONObject(String(cipher.doFinal(blob.copyOfRange(12, blob.size)), Charsets.UTF_8))
    }
    @Synchronized private fun write(value: JSONObject) {
        val cipher = Cipher.getInstance("AES/GCM/NoPadding").apply { init(Cipher.ENCRYPT_MODE, key()) }
        val data = cipher.iv + cipher.doFinal(value.toString().toByteArray(Charsets.UTF_8))
        check(preferences.edit().putString("vault", Base64.encodeToString(data, Base64.NO_WRAP)).commit()) { "Не удалось сохранить клиента" }
    }
    @Synchronized fun profiles(): List<ClientProfile> {
        val array = read().optJSONArray("clients") ?: return emptyList()
        return (0 until array.length()).map { val value = array.getJSONObject(it); ClientProfile(value.getString("id"), value.apply { remove("id"); remove("cookie") }.toString()) }
    }
    @Synchronized fun save(config: String, id: String = UUID.randomUUID().toString()): String {
        val vault = read()
        val clients = profiles().filterNot { it.id == id } + ClientProfile(id, config)
        vault.put("clients", JSONArray().apply { clients.forEach { put(it.withId()) } })
        vault.put("selected", id); write(vault); return id
    }
    @Synchronized fun delete(id: String) {
        val vault = read(); val remaining = profiles().filterNot { it.id == id }
        vault.put("clients", JSONArray().apply { remaining.forEach { put(it.withId()) } })
        if (vault.optString("selected") == id) vault.put("selected", remaining.firstOrNull()?.id ?: "")
        write(vault)
    }
    @Synchronized fun selectedId(): String = read().optString("selected")
    @Synchronized fun select(id: String) { write(read().put("selected", id)) }
    @Synchronized fun cookie(): String = read().optString("vkCookie")
    @Synchronized fun setCookie(value: String) { write(read().put("vkCookie", value)) }
    @Synchronized fun dion(): String = read().optString("dionAuthorization")
    @Synchronized fun setDion(value: String) { write(read().put("dionAuthorization", value)) }
    @Synchronized fun renewDion(value: String): Boolean = runCatching {
        val vault = read()
        val current = vault.optString("dionAuthorization")
        if (current.isBlank() || JSONObject(current).getString("authorization_id") != JSONObject(value).getString("authorization_id")) false
        else { write(vault.put("dionAuthorization", value)); true }
    }.getOrDefault(false)
    fun theme(): String = preferences.getString("theme", "system") ?: "system"
    fun setTheme(value: String) { preferences.edit().putString("theme", value).apply() }
    // Dypster: настройки внешнего вида и поведения
    fun anim(): String = preferences.getString("anim", "bright") ?: "bright"
    fun setAnim(value: String) { preferences.edit().putString("anim", value).apply() }
    fun flag(name: String): Boolean = preferences.getBoolean(name, false)
    fun text(name: String, def: String = ""): String = preferences.getString(name, def) ?: def
    fun setText(name: String, value: String) { preferences.edit().putString(name, value).apply() }
    fun bypass(): Set<String> = preferences.getStringSet("bypass", emptySet())?.toSet() ?: emptySet()
    fun setBypass(value: Set<String>) { preferences.edit().putStringSet("bypass", value).apply() }
    fun deviceId(): String = text("deviceId").ifBlank { UUID.randomUUID().toString().also { setText("deviceId", it) } }
    /** Число потоков у ключа (ползунок в продвинутом режиме). */
    @Synchronized fun updateWorkers(id: String, workers: Int) {
        val vault = read()
        val clients = profiles().map { if (it.id == id) ClientProfile(id, JSONObject(it.config).put("workers", workers.coerceIn(3, 30)).toString()) else it }
        vault.put("clients", JSONArray().apply { clients.forEach { put(it.withId()) } }); write(vault)
    }
    /** Обновить список встреч DION в ключе (из ответа сервера). */
    @Synchronized fun updateRooms(id: String, rooms: List<String>) {
        val p = profiles().firstOrNull { it.id == id } ?: return
        val cfg = JSONObject(p.config)
        val cur = cfg.optJSONArray("hashes")?.let { a -> (0 until a.length()).map { a.optString(it) } } ?: emptyList()
        val norm = { r: String -> r.substringAfterLast('/').substringAfter("dion://") }
        if (rooms.isEmpty() || cur.map(norm) == rooms.map(norm)) return
        cfg.put("hashes", JSONArray(rooms.map { "dion://" + norm(it) }))
        val vault = read()
        val clients = profiles().map { if (it.id == id) ClientProfile(id, cfg.toString()) else it }
        vault.put("clients", JSONArray().apply { clients.forEach { put(it.withId()) } }); write(vault)
    }
    fun setFlag(name: String, value: Boolean) { preferences.edit().putBoolean(name, value).apply() }
}

internal enum class ConnectionPhase { IDLE, CONNECTING, CONNECTED, FAILED }
internal data class VpnState(
    val phase: ConnectionPhase = ConnectionPhase.IDLE, val clientId: String? = null,
    val message: String = "Готов к подключению", val up: Long = 0, val down: Long = 0,
    val workers: Int = 0, val target: Int = 0, val since: Long = 0,
)
internal data class LogEntry(val time: Long, val message: String)
/** Dypster: ответ сервера на отметку приложения. */
internal data class HelloInfo(val exit: String, val country: String, val expires: Long, val announce: String,
    val latestVersion: String, val latestCode: Int, val apkUrl: String, val limitExceeded: Boolean, val maxDevices: Int)
internal object ConnectorState {
    val state = MutableStateFlow(VpnState())
    val hello = MutableStateFlow<HelloInfo?>(null)
    private val entries = MutableStateFlow<List<LogEntry>>(emptyList())
    val logs = entries.asStateFlow()
    @Synchronized fun log(message: String) { entries.value = (entries.value + LogEntry(System.currentTimeMillis(), message.take(4000))).takeLast(2000) }
    fun clearLogs() { entries.value = emptyList() }
}
