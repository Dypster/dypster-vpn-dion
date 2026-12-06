package com.prodject.vbridge.android

import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties

// Экран «Лицензии»: минимальные правовые сведения, которых требует GPL-3.0 для интерактивных программ.
@OptIn(ExperimentalMaterial3Api::class)
@Composable internal fun AboutScreen(onDismiss: () -> Unit) {
    Dialog(onDismissRequest = onDismiss, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        Scaffold(topBar = {
            TopAppBar(title = { Text("Лицензии") }, navigationIcon = {
                IconButton(onClick = onDismiss) { Icon(Icons.AutoMirrored.Rounded.ArrowBack, "Назад") }
            })
        }) { padding ->
            Column(Modifier.fillMaxSize().padding(padding).padding(horizontal = 24.dp).verticalScroll(rememberScrollState()),
                horizontalAlignment = Alignment.CenterHorizontally) {
                Image(painterResource(R.drawable.ic_dypster_mark), null, Modifier.padding(top = 16.dp).size(72.dp))
                Text("Dypster VPN", fontFamily = Unbounded, fontSize = 24.sp, modifier = Modifier.padding(top = 14.dp))
                Text("Версия ${BuildConfig.VERSION_NAME}", color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(top = 6.dp))
                Text(
                    "Программа распространяется на условиях лицензии GNU General Public License версии 3 и включает свободный код сторонних авторов. " +
                    "Программа предоставляется «как есть», без каких-либо гарантий. Исходный код и полные тексты лицензий можно получить у Dypster.",
                    fontSize = 13.sp, lineHeight = 19.sp, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(top = 24.dp, bottom = 24.dp))
            }
        }
    }
}
