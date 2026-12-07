package com.prodject.vbridge.android

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties

/** Что нужно экрану настроек от главной активности. */
internal class SettingsActions(
    val onTheme: (String) -> Unit,
    val onAnim: (String) -> Unit,
    val onFlag: (String, Boolean) -> Unit,
    val onKillSwitch: () -> Unit,
    val onVkLogin: () -> Unit,
    val onVkLogout: () -> Unit,
    val onDionLogin: () -> Unit,
    val onDionLogout: () -> Unit,
    val onLicenses: () -> Unit,
    val onApps: () -> Unit,
    val onDeviceName: (String) -> Unit,
    val onWorkers: (Int) -> Unit,
)

@Composable internal fun SettingsScreen(
    theme: String, anim: String, flags: Map<String, Boolean>,
    hasVk: Boolean, hasDion: Boolean, busy: Boolean, bypassCount: Int, deviceName: String, workers: Int,
    actions: SettingsActions, onDismiss: () -> Unit,
) {
    val c = MaterialTheme.colorScheme
    val dark = c.background.luminance() < 0.5f
    Dialog(onDismissRequest = onDismiss, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        Surface(color = c.background, modifier = Modifier.fillMaxSize()) {
            Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = 18.dp, vertical = 18.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Surface(onClick = onDismiss, shape = RoundedCornerShape(14.dp), color = c.surface, modifier = Modifier.size(44.dp)) {
                        Box(contentAlignment = Alignment.Center) { Icon(Icons.AutoMirrored.Rounded.ArrowBack, "Назад") }
                    }
                    Text("Настройки", fontFamily = Unbounded, fontSize = 22.sp, modifier = Modifier.padding(start = 12.dp))
                }

                Section("Оформление")
                Card {
                    Text("Тема", fontSize = 15.sp, fontWeight = FontWeight.Medium)
                    Segmented(listOf("system" to "Авто", "dark" to "Тёмная", "light" to "Светлая"), theme, dark, actions.onTheme)
                    Text("Анимации", fontSize = 15.sp, fontWeight = FontWeight.Medium, modifier = Modifier.padding(top = 4.dp))
                    Segmented(listOf("bright" to "Яркие", "calm" to "Спокойные", "none" to "Без"), anim, dark, actions.onAnim)
                }

                Section("Подключение")
                Card(padded = false) {
                    Toggle("Подключаться при включении телефона", "VPN включится сам после перезагрузки", flags["bootConnect"] == true, dark) { actions.onFlag("bootConnect", it) }
                    Toggle("Подключаться на мобильном интернете", "Когда выключается Wi-Fi. Если вы отключили VPN сами — не включит до следующего Wi-Fi", flags["autoMobile"] == true, dark) { actions.onFlag("autoMobile", it) }
                    Toggle("Сообщать о переподключении", "Обычно всё происходит молча", flags["notifyReconnect"] == true, dark) { actions.onFlag("notifyReconnect", it) }
                    LinkRow("Блокировать интернет без VPN", "Включается в настройках Android: «Постоянная VPN» и «Блокировать без VPN»", actions.onKillSwitch)
                }

                Section("Приложения")
                Card(padded = false) {
                    LinkRow("Приложения мимо VPN", if (bypassCount == 0) "Банки, Госуслуги и другие — напрямую" else "Выбрано: $bypassCount", actions.onApps)
                    if (android.os.Build.VERSION.SDK_INT >= 33)
                        Toggle("Российские сайты напрямую", "Сайты и сервисы с российскими адресами идут без VPN — быстрее. Применится при следующем подключении",
                            flags["ruDirect"] == true, dark) { actions.onFlag("ruDirect", it) }
                    else Text("«Российские сайты напрямую» доступно на Android 13 и новее", fontSize = 12.sp, color = c.onSurfaceVariant,
                        modifier = Modifier.padding(horizontal = 14.dp, vertical = 12.dp))
                }
                Card {
                    var name by remember(deviceName) { mutableStateOf(deviceName) }
                    Text("Имя устройства", fontSize = 15.sp, fontWeight = FontWeight.Medium)
                    Text("Так Dypster увидит это устройство в списке", fontSize = 12.sp, color = c.onSurfaceVariant)
                    OutlinedTextField(name, { if (it.length <= 40) name = it }, singleLine = true, shape = RoundedCornerShape(14.dp),
                        modifier = Modifier.fillMaxWidth(), trailingIcon = {
                            if (name != deviceName) TextButton(onClick = { actions.onDeviceName(name.trim()) }) { Text("OK") }
                        })
                }

                Section("Защита и режим")
                Card(padded = false) {
                    Toggle("Вход по PIN или отпечатку", "Спросит при открытии приложения", flags["lock"] == true, dark) { actions.onFlag("lock", it) }
                    Toggle("Запретить скриншоты", "В самом приложении", flags["secure"] == true, dark) { actions.onFlag("secure", it) }
                    Toggle("Продвинутый режим", "Журнал, свои ключи, вход в VK и DION", flags["advanced"] == true, dark) { actions.onFlag("advanced", it) }
                }

                if (flags["advanced"] == true) {
                    Section("Продвинутое")
                    Card {
                        var w by remember(workers) { mutableFloatStateOf(workers.toFloat()) }
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Text("Потоки", fontSize = 15.sp, fontWeight = FontWeight.Medium, modifier = Modifier.weight(1f))
                            Text(w.toInt().toString(), fontFamily = Unbounded, fontSize = 18.sp, color = if (dark) Lime else c.primary)
                        }
                        Slider(w, { w = it }, valueRange = 3f..30f, steps = 26, onValueChangeFinished = { actions.onWorkers(w.toInt()) },
                            colors = SliderDefaults.colors(thumbColor = Lime, activeTrackColor = Lime))
                        Text("Больше потоков — быстрее, но выше шанс, что сервис их ограничит. Применится при следующем подключении.",
                            fontSize = 12.sp, color = c.onSurfaceVariant)
                    }
                    Card {
                        Text("Аккаунт VK", fontSize = 15.sp, fontWeight = FontWeight.Medium)
                        Text(if (hasVk) "Сохранён на этом устройстве" else "Нужен только для ключей через звонки VK",
                            fontSize = 12.sp, color = c.onSurfaceVariant)
                        if (hasVk) OutlinedButton(onClick = actions.onVkLogout) { Text("Выйти из VK") }
                        else OutlinedButton(onClick = actions.onVkLogin) { Text("Войти в VK") }
                        HorizontalDivider(color = c.outlineVariant, modifier = Modifier.padding(vertical = 4.dp))
                        Text("Аккаунт DION", fontSize = 15.sp, fontWeight = FontWeight.Medium)
                        Text(if (hasDion) "Сохранён на этом устройстве" else "Не нужен, если в ключе есть встречи DION",
                            fontSize = 12.sp, color = c.onSurfaceVariant)
                        if (hasDion) OutlinedButton(onClick = actions.onDionLogout) { Text("Выйти из DION") }
                        else OutlinedButton(onClick = actions.onDionLogin, enabled = !busy) { Text("Войти в DION") }
                    }
                }

                Card(padded = false) {
                    Row(Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 16.dp), verticalAlignment = Alignment.CenterVertically) {
                        Text("Версия ${BuildConfig.VERSION_NAME}", fontSize = 15.sp, fontWeight = FontWeight.Medium, modifier = Modifier.weight(1f))
                    }
                }
                Text("Лицензии", fontSize = 12.sp, color = c.onSurfaceVariant, modifier = Modifier.align(Alignment.CenterHorizontally)
                    .clip(RoundedCornerShape(8.dp)).clickable(onClick = actions.onLicenses).padding(10.dp))
            }
        }
    }
}

@Composable private fun Section(title: String) {
    Text(title.uppercase(), fontSize = 12.sp, fontWeight = FontWeight.SemiBold, letterSpacing = 1.5.sp,
        color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(top = 6.dp))
}

@Composable private fun Card(padded: Boolean = true, content: @Composable ColumnScope.() -> Unit) {
    Surface(shape = RoundedCornerShape(20.dp), color = MaterialTheme.colorScheme.surface, modifier = Modifier.fillMaxWidth()) {
        Column(Modifier.padding(if (padded) 14.dp else 0.dp), verticalArrangement = Arrangement.spacedBy(if (padded) 10.dp else 0.dp), content = content)
    }
}

@Composable private fun Segmented(options: List<Pair<String, String>>, current: String, dark: Boolean, onPick: (String) -> Unit) {
    val c = MaterialTheme.colorScheme
    Row(Modifier.fillMaxWidth().clip(RoundedCornerShape(14.dp)).background(c.background).padding(4.dp), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        options.forEach { (id, label) ->
            val sel = id == current
            val bg by animateColorAsState(if (sel) Lime else Color.Transparent, tween(250), label = "seg")
            Box(Modifier.weight(1f).clip(RoundedCornerShape(11.dp)).background(bg).clickable(role = Role.RadioButton) { onPick(id) }
                .padding(vertical = 10.dp), contentAlignment = Alignment.Center) {
                Text(label, fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = if (sel) Graphite else c.onSurface, maxLines = 1, textAlign = androidx.compose.ui.text.style.TextAlign.Center)
            }
        }
    }
}

@Composable private fun Toggle(label: String, hint: String, on: Boolean, dark: Boolean, onChange: (Boolean) -> Unit) {
    val c = MaterialTheme.colorScheme
    Row(Modifier.fillMaxWidth().clickable(role = Role.Switch) { onChange(!on) }.padding(horizontal = 14.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f).padding(end = 12.dp)) {
            Text(label, fontSize = 15.sp, fontWeight = FontWeight.Medium)
            Text(hint, fontSize = 12.sp, color = c.onSurfaceVariant, modifier = Modifier.padding(top = 2.dp))
        }
        val track by animateColorAsState(if (on) Lime else if (dark) Color(0xFF33352D) else Color(0xFFD5D8C8), tween(250), label = "track")
        val knobX by animateDpAsState(if (on) 23.dp else 3.dp, tween(250), label = "knob")
        Box(Modifier.size(width = 48.dp, height = 28.dp).clip(RoundedCornerShape(999.dp)).background(track)) {
            Box(Modifier.offset(x = knobX, y = 3.dp).size(22.dp).clip(CircleShape).background(if (on) Graphite else c.onSurfaceVariant))
        }
    }
}

@Composable private fun LinkRow(label: String, hint: String, onClick: () -> Unit) {
    val c = MaterialTheme.colorScheme
    Row(Modifier.fillMaxWidth().clickable(onClick = onClick).padding(horizontal = 14.dp, vertical = 12.dp), verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f).padding(end = 12.dp)) {
            Text(label, fontSize = 15.sp, fontWeight = FontWeight.Medium)
            Text(hint, fontSize = 12.sp, color = c.onSurfaceVariant, modifier = Modifier.padding(top = 2.dp))
        }
        Icon(Icons.Rounded.ChevronRight, null, tint = c.onSurfaceVariant)
    }
}
