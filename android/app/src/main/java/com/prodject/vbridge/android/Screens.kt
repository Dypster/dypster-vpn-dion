package com.prodject.vbridge.android

import androidx.compose.animation.core.*
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.togetherWith
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.foundation.*
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowForward
import androidx.compose.material.icons.automirrored.rounded.Notes
import androidx.compose.material.icons.rounded.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.ui.draw.scale
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

@Composable internal fun HomeScreen(state: VpnState, profile: ClientProfile?, anim: String, onConnect: () -> Unit, onClients: () -> Unit, onAdd: () -> Unit) {
    val bright = anim == "bright"
    val still = anim == "none"
    val c = MaterialTheme.colorScheme
    val dark = c.background.luminance() < 0.5f
    val connected = state.phase == ConnectionPhase.CONNECTED
    val connecting = state.phase == ConnectionPhase.CONNECTING
    val failed = state.phase == ConnectionPhase.FAILED
    var now by remember { mutableLongStateOf(System.currentTimeMillis()) }
    var speed by remember { mutableStateOf("0.0") }
    LaunchedEffect(connected) {
        var lastBytes = ConnectorState.state.value.down + ConnectorState.state.value.up
        while (connected) {
            delay(1000)
            now = System.currentTimeMillis()
            val cur = ConnectorState.state.value
            val total = cur.down + cur.up
            speed = "%.1f".format(Locale.ROOT, (total - lastBytes).coerceAtLeast(0) * 8 / 1_000_000.0)
            lastBytes = total
        }
    }
    val accentText = if (dark) Lime else c.primary
    val inf = rememberInfiniteTransition(label = "home")
    val hello by ConnectorState.hello.collectAsState()
    val uri = LocalUriHandler.current
    val expires = (profile?.expires ?: 0L).takeIf { it > 0 } ?: (hello?.expires ?: 0L)
    val expiresText = if (expires > 0) SimpleDateFormat("dd.MM.yyyy", Locale("ru")).format(Date(expires * 1000)) else null
    var checking by remember { mutableStateOf(false) }
    if (checking && profile != null) CheckDialog(state, profile, accentText) { checking = false }
    Column(Modifier.fillMaxSize().padding(horizontal = 20.dp).padding(bottom = 20.dp), horizontalAlignment = Alignment.CenterHorizontally) {
        Spacer(Modifier.height(12.dp))
        Text(when { connected -> "VPN ВКЛЮЧЁН"; connecting -> "ПОДОЖДИТЕ"; else -> "VPN ВЫКЛЮЧЕН" },
            fontSize = 13.sp, fontWeight = FontWeight.SemiBold, letterSpacing = 2.sp, color = if (connected) accentText else c.onSurfaceVariant)
        Text(when { connected -> "Вы под защитой"; connecting -> "Подключаемся…"; profile == null -> "Добавьте ключ"; else -> "Нажмите, чтобы\nподключить" },
            fontFamily = Unbounded, fontSize = 28.sp, lineHeight = 34.sp, textAlign = TextAlign.Center, color = c.onBackground, modifier = Modifier.padding(top = 8.dp))
        Text(if (connecting) "ищем рабочий путь" else " ", fontSize = 15.sp, color = c.onSurfaceVariant, modifier = Modifier.padding(top = 6.dp))
        hello?.announce?.takeIf { it.isNotBlank() }?.let { text ->
            Surface(shape = RoundedCornerShape(16.dp), color = accentText.copy(alpha = 0.10f), modifier = Modifier.fillMaxWidth().padding(top = 10.dp)) {
                Row(Modifier.padding(12.dp), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    Icon(Icons.Rounded.Campaign, null, tint = accentText)
                    Text(text, fontSize = 14.sp)
                }
            }
        }
        hello?.takeIf { it.latestCode > BuildConfig.VERSION_CODE && it.apkUrl.startsWith("https://") }?.let { h ->
            Surface(onClick = { runCatching { uri.openUri(h.apkUrl) } }, shape = RoundedCornerShape(16.dp), color = c.surface,
                modifier = Modifier.fillMaxWidth().padding(top = 8.dp)) {
                Row(Modifier.padding(12.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    Icon(Icons.Rounded.SystemUpdate, null, tint = accentText)
                    Text("Доступна версия ${h.latestVersion} — нажмите, чтобы скачать", fontSize = 14.sp, modifier = Modifier.weight(1f))
                }
            }
        }

        Box(Modifier.weight(1f).fillMaxWidth(), contentAlignment = Alignment.Center) {
            val btn = 210.dp
            if (connected && !still) {
                val glow by inf.animateFloat(0.25f, 0.5f, infiniteRepeatable(tween(1300, easing = FastOutSlowInEasing), RepeatMode.Reverse), label = "glow")
                Box(Modifier.size(btn * 1.6f).background(Brush.radialGradient(listOf(Lime.copy(alpha = glow), Color.Transparent)), CircleShape))
            }
            if (connecting && bright) {
                repeat(3) { i ->
                    val p by inf.animateFloat(0f, 1f, infiniteRepeatable(tween(1800, easing = LinearOutSlowInEasing), initialStartOffset = StartOffset(i * 600)), label = "ring$i")
                    Box(Modifier.size(btn).graphicsLayer { val s = 0.72f + 0.83f * p; scaleX = s; scaleY = s; alpha = 0.75f * (1f - p) }.border(2.dp, Lime, CircleShape))
                }
                val rot by inf.animateFloat(0f, 360f, infiniteRepeatable(tween(1100, easing = LinearEasing)), label = "orbit")
                Canvas(Modifier.size(btn + 28.dp).graphicsLayer { rotationZ = rot }) {
                    drawArc(Lime, -90f, 110f, false, style = Stroke(width = 3.dp.toPx(), cap = StrokeCap.Round))
                    drawArc(Lime.copy(alpha = 0.35f), 20f, 70f, false, style = Stroke(width = 3.dp.toPx(), cap = StrokeCap.Round))
                }
            }
            val float by inf.animateFloat(0f, -4f, infiniteRepeatable(tween(2000, easing = FastOutSlowInEasing), RepeatMode.Reverse), label = "float")
            val sparkScale by inf.animateFloat(1f, 1.12f, infiniteRepeatable(tween(1500, easing = FastOutSlowInEasing), RepeatMode.Reverse), label = "spark")
            val idleBg = if (dark) Color(0xFF26281F) else Color(0xFFE7E9DE)
            val bg by animateColorAsState(if (connected) Lime else idleBg, tween(500), label = "bg")
            val fg = when { connected -> Graphite; connecting -> accentText; else -> c.onBackground }
            Surface(onClick = { if (profile == null) onAdd() else onConnect() }, shape = CircleShape, color = bg, contentColor = fg,
                modifier = Modifier.size(btn).graphicsLayer { translationY = if (bright && !connected && !connecting) float.dp.toPx() else 0f }
                    .semantics { contentDescription = when { connected -> "Отключить VPN"; connecting -> "Отменить подключение"; profile == null -> "Добавить ключ"; else -> "Включить VPN" } }) {
                Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.Center) {
                    Icon(painterResource(R.drawable.ic_spark), null, Modifier.size(64.dp).graphicsLayer {
                        val s = if (connected && !still) sparkScale else 1f; scaleX = s; scaleY = s; rotationZ = if (connected && bright) (sparkScale - 1f) * 375f else 0f })
                    Text(when { connected -> "ОТКЛЮЧИТЬ"; connecting -> "ОТМЕНА"; profile == null -> "ДОБАВИТЬ"; else -> "ВКЛЮЧИТЬ" },
                        fontFamily = Unbounded, fontSize = 15.sp, letterSpacing = 1.sp, modifier = Modifier.padding(top = 10.dp))
                }
            }
        }

        if (failed) Surface(shape = RoundedCornerShape(18.dp), color = c.surface, modifier = Modifier.fillMaxWidth().padding(bottom = 10.dp)) {
            Column(Modifier.padding(16.dp)) {
                Text("Подключение временно недоступно", fontWeight = FontWeight.SemiBold, fontSize = 15.sp)
                Text("Ожидайте, скоро починим.", fontSize = 14.sp, color = c.onSurfaceVariant, modifier = Modifier.padding(top = 4.dp))
            }
        }
        AnimatedContent(connected, transitionSpec = { (fadeIn(tween(400)) + slideInVertically { it / 4 }) togetherWith fadeOut(tween(200)) }, label = "bottom") { on ->
            if (on) Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    InfoTile("Время подключения", duration(now - state.since), null, Modifier.weight(1f))
                    InfoTile("Скорость", speed, "Мбит/с", Modifier.weight(1f))
                }
                Surface(shape = RoundedCornerShape(18.dp), color = c.surface, modifier = Modifier.fillMaxWidth()) {
                    Row(Modifier.padding(horizontal = 16.dp, vertical = 14.dp), verticalAlignment = Alignment.CenterVertically) {
                        Column(Modifier.weight(1f)) {
                            Text("Выход в интернет", fontSize = 12.sp, color = c.onSurfaceVariant)
                            Text(hello?.takeIf { it.exit.isNotBlank() }?.let { "${it.exit} · ${it.country}" } ?: "Германия · через Dypster",
                                fontSize = 16.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.padding(top = 4.dp))
                        }
                        Text("защищено", fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = accentText,
                            modifier = Modifier.clip(RoundedCornerShape(999.dp)).background(accentText.copy(alpha = 0.13f)).padding(horizontal = 10.dp, vertical = 6.dp))
                    }
                }
            } else Surface(onClick = { if (profile == null) onAdd() else onClients() }, shape = RoundedCornerShape(18.dp), color = c.surface, modifier = Modifier.fillMaxWidth()) {
                Row(Modifier.padding(16.dp), verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text("Ключ", fontSize = 12.sp, color = c.onSurfaceVariant)
                        Text(profile?.name ?: "Нет ключа — нажмите, чтобы добавить", fontSize = 16.sp, fontWeight = FontWeight.SemiBold,
                            maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.padding(top = 4.dp))
                        if (profile != null && expiresText != null) Text("действует до $expiresText", fontSize = 12.sp, color = c.onSurfaceVariant, modifier = Modifier.padding(top = 2.dp))
                    }
                    Icon(Icons.Rounded.ChevronRight, null, tint = c.onSurfaceVariant)
                }
            }
        }
        if (connected) TextButton(onClick = { checking = true }, modifier = Modifier.padding(top = 4.dp)) {
            Icon(Icons.Rounded.NetworkCheck, null, Modifier.size(18.dp), tint = accentText)
            Text("  Проверить связь", color = accentText, fontWeight = FontWeight.SemiBold)
        }
    }
}

@Composable private fun CheckDialog(state: VpnState, profile: ClientProfile, accent: Color, onDismiss: () -> Unit) {
    val ctx = androidx.compose.ui.platform.LocalContext.current
    val uri = LocalUriHandler.current
    var server by remember { mutableStateOf<Boolean?>(null) }
    LaunchedEffect(Unit) { server = withContext(kotlinx.coroutines.Dispatchers.IO) { Hello.ping(ctx, profile) != null } }
    val tunnelOk = state.phase == ConnectionPhase.CONNECTED && state.workers > 0
    AlertDialog(onDismissRequest = onDismiss, confirmButton = { TextButton(onClick = onDismiss) { Text("Готово") } },
        title = { Text("Проверка связи", fontFamily = Unbounded, fontSize = 18.sp) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                CheckRow("Туннель", if (tunnelOk) "работает · ${state.workers} из ${state.target} потоков" else "нет рабочих потоков", tunnelOk, accent)
                CheckRow("Сервер Dypster", when (server) { null -> "проверяем…"; true -> "отвечает"; else -> "напрямую не отвечает (нормально при белых списках)" }, server, accent)
                Text("Скорость лучше всего проверить в браузере — он идёт через VPN:", fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                Button(onClick = { runCatching { uri.openUri("https://speed.cloudflare.com/") } },
                    colors = ButtonDefaults.buttonColors(containerColor = Lime, contentColor = Graphite)) { Text("Тест скорости") }
            }
        })
}

@Composable private fun CheckRow(title: String, value: String, ok: Boolean?, accent: Color) {
    Row(verticalAlignment = Alignment.CenterVertically) {
        Box(Modifier.size(10.dp).clip(CircleShape).background(when (ok) { true -> accent; false -> Color(0xFFE06C5A); null -> Color.Gray }))
        Column(Modifier.padding(start = 10.dp)) {
            Text(title, fontWeight = FontWeight.SemiBold, fontSize = 14.sp)
            Text(value, fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

@Composable private fun InfoTile(label: String, value: String, unit: String?, modifier: Modifier) {
    val c = MaterialTheme.colorScheme
    Surface(shape = RoundedCornerShape(18.dp), color = c.surface, modifier = modifier) {
        Column(Modifier.padding(horizontal = 16.dp, vertical = 14.dp)) {
            Text(label, fontSize = 12.sp, color = c.onSurfaceVariant)
            Row(verticalAlignment = Alignment.Bottom, modifier = Modifier.padding(top = 6.dp)) {
                Text(value, fontFamily = Unbounded, fontSize = 20.sp)
                if (unit != null) Text(" $unit", fontSize = 12.sp, color = c.onSurfaceVariant, modifier = Modifier.padding(bottom = 3.dp))
            }
        }
    }
}

@Composable private fun StatCard(label: String, value: String, icon: ImageVector, modifier: Modifier) {
    Surface(modifier, shape = RoundedCornerShape(22.dp), color = MaterialTheme.colorScheme.surface) {
        Column(Modifier.padding(18.dp), verticalArrangement = Arrangement.spacedBy(7.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) { Icon(icon, null, Modifier.size(16.dp), tint = MaterialTheme.colorScheme.primary); Spacer(Modifier.width(6.dp)); Text(label, fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant) }
            Text(value, fontSize = 23.sp, fontWeight = FontWeight.SemiBold, letterSpacing = (-0.5).sp)
        }
    }
}
@Composable internal fun ImportOption(label: String, icon: ImageVector, modifier: Modifier, onClick: () -> Unit) {
    Surface(onClick = onClick, modifier = modifier, shape = RoundedCornerShape(18.dp), color = MaterialTheme.colorScheme.surfaceContainer) {
        Column(Modifier.padding(vertical = 19.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Icon(icon, label, tint = MaterialTheme.colorScheme.primary); Text(label, fontSize = 13.sp, fontWeight = FontWeight.Medium)
        }
    }
}
@Composable internal fun ClientsScreen(profiles: List<ClientProfile>, selected: String, state: VpnState, advanced: Boolean,
    onSelect: (String) -> Unit, onPaste: () -> Unit, onQr: () -> Unit, onFile: () -> Unit,
    onEdit: (ClientProfile) -> Unit, onDelete: (ClientProfile) -> Unit) {
    val c = MaterialTheme.colorScheme
    val dark = c.background.luminance() < 0.5f
    val accent = if (dark) Lime else c.primary
    LazyColumn(Modifier.fillMaxSize().padding(horizontal = 18.dp), verticalArrangement = Arrangement.spacedBy(10.dp), contentPadding = PaddingValues(bottom = 24.dp)) {
        item { Text("Ключи", fontFamily = Unbounded, fontSize = 22.sp, modifier = Modifier.padding(top = 4.dp, bottom = 6.dp)) }
        if (profiles.isEmpty()) item {
            Surface(shape = RoundedCornerShape(20.dp), color = c.surface, modifier = Modifier.fillMaxWidth()) {
                Text("Ключей пока нет. Нажмите на ссылку-ключ из VK — приложение откроется и добавит его само. Или воспользуйтесь кнопками ниже.",
                    fontSize = 14.sp, lineHeight = 20.sp, color = c.onSurfaceVariant, modifier = Modifier.padding(16.dp))
            }
        }
        items(profiles, key = { it.id }) { p ->
            var menu by remember { mutableStateOf(false) }
            val isSel = p.id == selected
            val active = p.id == state.clientId && state.phase == ConnectionPhase.CONNECTED
            Surface(onClick = { onSelect(p.id) }, shape = RoundedCornerShape(20.dp), color = c.surface,
                border = if (isSel) BorderStroke(2.dp, accent) else null) {
                Row(Modifier.fillMaxWidth().padding(14.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(14.dp)) {
                    Box(Modifier.size(44.dp).clip(RoundedCornerShape(14.dp)).background(if (isSel) Lime else c.surfaceContainer), contentAlignment = Alignment.Center) {
                        Icon(if (isSel) Icons.Rounded.Check else Icons.Rounded.Key, null, tint = if (isSel) Graphite else c.onSurfaceVariant)
                    }
                    Column(Modifier.weight(1f)) {
                        Text(p.name, fontSize = 16.sp, fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        Text(when { active -> "подключён"; isSel -> "основной"; else -> "нажмите, чтобы выбрать" }, fontSize = 13.sp,
                            color = if (active) accent else c.onSurfaceVariant, modifier = Modifier.padding(top = 2.dp))
                    }
                    Box {
                        IconButton(onClick = { menu = true }) { Icon(Icons.Rounded.MoreVert, "Действия с ключом ${p.name}", tint = c.onSurfaceVariant) }
                        DropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
                            if (advanced) DropdownMenuItem(text = { Text("Изменить") }, onClick = { menu = false; onEdit(p) }, leadingIcon = { Icon(Icons.Rounded.Edit, null) })
                            DropdownMenuItem(text = { Text("Удалить") }, onClick = { menu = false; onDelete(p) }, leadingIcon = { Icon(Icons.Rounded.DeleteOutline, null) })
                        }
                    }
                }
            }
        }
        item { Text("ДОБАВИТЬ КЛЮЧ", fontSize = 12.sp, fontWeight = FontWeight.SemiBold, letterSpacing = 1.5.sp, color = c.onSurfaceVariant, modifier = Modifier.padding(top = 10.dp)) }
        item {
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                KeyAction("Вставить", Icons.Rounded.ContentPaste, accent, Modifier.weight(1f), onPaste)
                KeyAction("QR-код", Icons.Rounded.QrCodeScanner, accent, Modifier.weight(1f), onQr)
                KeyAction("Из файла", Icons.Rounded.UploadFile, accent, Modifier.weight(1f), onFile)
            }
        }
        item {
            Text("Ключ присылает Dypster в VK. Достаточно нажать на ссылку — приложение откроется и добавит ключ само.",
                fontSize = 13.sp, lineHeight = 19.sp, color = c.onSurfaceVariant, modifier = Modifier.padding(top = 4.dp))
        }
    }
}

@Composable private fun KeyAction(label: String, icon: ImageVector, tint: Color, modifier: Modifier, onClick: () -> Unit) {
    Surface(onClick = onClick, shape = RoundedCornerShape(18.dp), color = MaterialTheme.colorScheme.surface, modifier = modifier) {
        Column(Modifier.padding(vertical = 18.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Icon(icon, null, Modifier.size(26.dp), tint = tint)
            Text(label, fontSize = 13.sp, fontWeight = FontWeight.SemiBold)
        }
    }
}

@Composable internal fun LogsScreen(logs: List<LogEntry>, onClear: () -> Unit, onExport: () -> Unit) {
    val colors = MaterialTheme.colorScheme
    val uriHandler = LocalUriHandler.current
    Column(Modifier.fillMaxSize().padding(horizontal = 24.dp)) {
        Row(Modifier.fillMaxWidth().padding(top = 12.dp, bottom = 16.dp), verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) { Text("Журнал подключений", fontSize = 26.sp, fontWeight = FontWeight.Bold, letterSpacing = (-0.7).sp); Text("События текущего сеанса приложения", fontSize = 12.sp, color = colors.onSurfaceVariant, modifier = Modifier.padding(top = 6.dp)) }
            IconButton(onClick = onExport, enabled = logs.isNotEmpty()) { Icon(Icons.Rounded.IosShare, "Экспорт журнала") }
            IconButton(onClick = onClear) { Icon(Icons.Rounded.DeleteSweep, "Очистить журнал") }
        }
        if (logs.isEmpty()) Box(Modifier.weight(1f).fillMaxWidth(), contentAlignment = Alignment.Center) {
            Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(14.dp)) {
                Icon(Icons.AutoMirrored.Rounded.Notes, null, Modifier.size(42.dp), tint = colors.primary)
                Text("Журнал пуст", fontSize = 19.sp, fontWeight = FontWeight.SemiBold)
                Text("Здесь появятся события подключения", fontSize = 12.sp, color = colors.onSurfaceVariant)
            }
        } else LazyColumn(verticalArrangement = Arrangement.spacedBy(8.dp), contentPadding = PaddingValues(bottom = 24.dp)) {
            items(logs.reversed()) { entry -> Surface(shape = RoundedCornerShape(16.dp), color = colors.surface) {
                Column(Modifier.fillMaxWidth().padding(14.dp)) {
                    Text(SimpleDateFormat("HH:mm:ss", Locale.ROOT).format(Date(entry.time)), fontSize = 10.sp, color = colors.primary, fontWeight = FontWeight.Medium)
                    SelectionContainer { Text(entry.message, fontSize = 12.sp, lineHeight = 18.sp, modifier = Modifier.padding(top = 5.dp)) }
                    Regex("https://dion\\.vc/event/[A-Za-z0-9._~%=-]+").find(entry.message)?.value?.let { call ->
                        TextButton(onClick = { runCatching { uriHandler.openUri(call) } }) { Text("Открыть звонок DION") }
                    }
                }
            } }
        }
    }
}
internal fun bytes(count: Long): String = when { count < 1024 -> "$count Б"; count < 1024 * 1024 -> "%.1f КБ".format(count / 1024.0); count < 1024 * 1024 * 1024 -> "%.1f МБ".format(count / 1048576.0); else -> "%.2f ГБ".format(count / 1073741824.0) }
internal fun duration(ms: Long): String { val seconds = (ms.coerceAtLeast(0) / 1000); return "%02d:%02d:%02d".format(seconds / 3600, seconds / 60 % 60, seconds % 60) }
