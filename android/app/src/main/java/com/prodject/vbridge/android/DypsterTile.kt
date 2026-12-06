package com.prodject.vbridge.android

import android.content.Intent
import android.net.VpnService
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService
import androidx.core.content.ContextCompat

/** Dypster: плитка «Dypster VPN» в шторке быстрых настроек. */
class DypsterTile : TileService() {
    override fun onStartListening() { refresh() }

    override fun onClick() {
        val phase = ConnectorState.state.value.phase
        if (phase == ConnectionPhase.CONNECTED || phase == ConnectionPhase.CONNECTING) {
            startService(Intent(this, ConnectorVpnService::class.java).setAction(ConnectorVpnService.STOP))
        } else {
            val id = runCatching { ClientStore(this).selectedId() }.getOrDefault("")
            if (id.isBlank() || VpnService.prepare(this) != null) {
                // нет ключа или нет разрешения на VPN — открываем приложение
                val open = Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                if (android.os.Build.VERSION.SDK_INT >= 34) startActivityAndCollapse(
                    android.app.PendingIntent.getActivity(this, 0, open, android.app.PendingIntent.FLAG_IMMUTABLE))
                else @Suppress("DEPRECATION") startActivityAndCollapse(open)
                return
            }
            ContextCompat.startForegroundService(this, Intent(this, ConnectorVpnService::class.java)
                .setAction(ConnectorVpnService.CONNECT).putExtra(ConnectorVpnService.CLIENT_ID, id))
        }
        refresh()
    }

    private fun refresh() {
        val tile = qsTile ?: return
        val phase = ConnectorState.state.value.phase
        tile.state = when (phase) { ConnectionPhase.CONNECTED -> Tile.STATE_ACTIVE; else -> Tile.STATE_INACTIVE }
        tile.label = "Dypster VPN"
        if (android.os.Build.VERSION.SDK_INT >= 29) tile.subtitle = when (phase) {
            ConnectionPhase.CONNECTED -> "включён"; ConnectionPhase.CONNECTING -> "подключение…"; else -> "выключен" }
        tile.updateTile()
    }
}
