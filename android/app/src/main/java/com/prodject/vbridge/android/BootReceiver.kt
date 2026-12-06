package com.prodject.vbridge.android

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.net.VpnService
import androidx.core.content.ContextCompat

/** Dypster: «Подключаться при включении телефона». */
class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != Intent.ACTION_BOOT_COMPLETED) return
        val store = ClientStore(context)
        if (!store.flag("bootConnect")) return
        if (VpnService.prepare(context) != null) return // разрешение на VPN ещё не выдано
        val id = runCatching { store.selectedId() }.getOrDefault("")
        if (id.isBlank()) return
        ContextCompat.startForegroundService(context, Intent(context, ConnectorVpnService::class.java)
            .setAction(ConnectorVpnService.CONNECT).putExtra(ConnectorVpnService.CLIENT_ID, id))
    }
}
