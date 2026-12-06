package com.prodject.vbridge.android

import android.content.Intent
import androidx.compose.foundation.Image
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.core.graphics.drawable.toBitmap
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

private data class AppItem(val pkg: String, val label: String, val icon: ImageBitmap?)

/** Банки, госуслуги и маркетплейсы, которым часто мешает зарубежный IP. */
internal val BANKS_AND_GOV = setOf(
    "ru.sberbankmobile", "ru.sberbank.sberbankid", "com.idamob.tinkoff.android", "ru.vtb24.mobilebanking.android",
    "ru.alfabank.mobile.android", "ru.raiffeisennews", "ru.gazprombank.android.mobilebank.app", "ru.psbank.online",
    "ru.rosbank.android", "ru.mkb.mobile", "com.openbank", "ru.pochta.bank", "ru.sovcombank.halvacard", "ru.otpbank.mobile",
    "ru.rshb.dbo", "ru.uralsib.mb", "ru.akbars.mobile", "ru.mts.money", "ru.ozon.fintech.finance", "ru.yoo.money",
    "ru.nspk.mirpay", "ru.nspk.sbpay", "ru.rostel", "ru.gosuslugi.pos", "ru.gosuslugi.goskey", "ru.mos.app", "ru.fns.lkfl",
    "ru.nalog.www", "ru.pfr.mobile", "ru.ozon.app.android", "com.wildberries.ru", "ru.beru.android", "ru.yandex.taxi",
)

@Composable internal fun AppsScreen(selected: Set<String>, onSave: (Set<String>) -> Unit, onDismiss: () -> Unit) {
    val c = MaterialTheme.colorScheme
    val ctx = LocalContext.current
    var apps by remember { mutableStateOf<List<AppItem>?>(null) }
    var picked by remember { mutableStateOf(selected) }
    var query by remember { mutableStateOf("") }
    LaunchedEffect(Unit) {
        apps = withContext(Dispatchers.IO) {
            val pm = ctx.packageManager
            pm.queryIntentActivities(Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER), 0)
                .map { it.activityInfo.applicationInfo }.distinctBy { it.packageName }.filter { it.packageName != ctx.packageName }
                .map { ai -> AppItem(ai.packageName, pm.getApplicationLabel(ai).toString(),
                    runCatching { pm.getApplicationIcon(ai).toBitmap(96, 96).asImageBitmap() }.getOrNull()) }
                .sortedBy { it.label.lowercase() }
        }
    }
    Dialog(onDismissRequest = { onSave(picked); onDismiss() }, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        Surface(color = c.background, modifier = Modifier.fillMaxSize()) {
            Column(Modifier.fillMaxSize().padding(18.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Surface(onClick = { onSave(picked); onDismiss() }, shape = RoundedCornerShape(14.dp), color = c.surface, modifier = Modifier.size(44.dp)) {
                        Box(contentAlignment = Alignment.Center) { Icon(Icons.AutoMirrored.Rounded.ArrowBack, "Назад") }
                    }
                    Text("Мимо VPN", fontFamily = Unbounded, fontSize = 22.sp, modifier = Modifier.padding(start = 12.dp).weight(1f))
                }
                Text("Отмеченные приложения работают напрямую, без VPN. Изменения применятся при следующем подключении.",
                    fontSize = 13.sp, color = c.onSurfaceVariant)
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Button(onClick = { picked = picked + (apps?.map { it.pkg }?.filter { it in BANKS_AND_GOV } ?: emptyList()) },
                        colors = ButtonDefaults.buttonColors(containerColor = Lime, contentColor = Graphite)) { Text("Банки и Госуслуги") }
                    OutlinedButton(onClick = { picked = emptySet() }) { Text("Сбросить") }
                }
                OutlinedTextField(query, { query = it }, placeholder = { Text("Поиск") }, singleLine = true, shape = RoundedCornerShape(14.dp), modifier = Modifier.fillMaxWidth())
                val list = apps
                if (list == null) Box(Modifier.fillMaxWidth().padding(24.dp), contentAlignment = Alignment.Center) { CircularProgressIndicator(color = Lime) }
                else LazyColumn(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                    items(list.filter { query.isBlank() || it.label.contains(query, true) }, key = { it.pkg }) { app ->
                        val on = app.pkg in picked
                        Row(Modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp)).clickable { picked = if (on) picked - app.pkg else picked + app.pkg }
                            .padding(vertical = 8.dp, horizontal = 6.dp), verticalAlignment = Alignment.CenterVertically) {
                            app.icon?.let { Image(it, null, Modifier.size(36.dp)) } ?: Spacer(Modifier.size(36.dp))
                            Text(app.label, fontSize = 15.sp, fontWeight = FontWeight.Medium, modifier = Modifier.padding(start = 12.dp).weight(1f))
                            Checkbox(on, { picked = if (on) picked - app.pkg else picked + app.pkg },
                                colors = CheckboxDefaults.colors(checkedColor = Lime, checkmarkColor = Graphite))
                        }
                    }
                }
            }
        }
    }
}
