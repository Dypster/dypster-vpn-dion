package com.prodject.vbridge.android

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.net.VpnService
import android.widget.RemoteViews
import androidx.core.content.ContextCompat

/** Dypster: виджет на рабочий стол — кнопка с искрой и статус. */
class DypsterWidget : AppWidgetProvider() {
    override fun onUpdate(context: Context, manager: AppWidgetManager, ids: IntArray) { render(context, manager, ids) }

    override fun onReceive(context: Context, intent: Intent) {
        super.onReceive(context, intent)
        if (intent.action == TOGGLE) toggle(context)
    }

    companion object {
        private const val TOGGLE = "com.dypster.vpn.dion.WIDGET_TOGGLE"

        fun updateAll(context: Context) {
            val manager = AppWidgetManager.getInstance(context)
            val ids = manager.getAppWidgetIds(ComponentName(context, DypsterWidget::class.java))
            if (ids.isNotEmpty()) render(context, manager, ids)
        }

        private fun render(context: Context, manager: AppWidgetManager, ids: IntArray) {
            val phase = ConnectorState.state.value.phase
            val on = phase == ConnectionPhase.CONNECTED
            val views = RemoteViews(context.packageName, R.layout.widget_dypster).apply {
                setInt(R.id.widget_btn, "setBackgroundResource", if (on) R.drawable.widget_btn_on else R.drawable.widget_btn_off)
                setImageViewResource(R.id.widget_icon, if (on) R.drawable.ic_spark_dark else R.drawable.ic_spark_light)
                setTextViewText(R.id.widget_status, when (phase) { ConnectionPhase.CONNECTED -> "включён"; ConnectionPhase.CONNECTING -> "подключение…"; else -> "выключен" })
                setTextColor(R.id.widget_status, if (on) 0xFFC8FF3D.toInt() else 0xFFA3A59A.toInt())
                val toggle = PendingIntent.getBroadcast(context, 0, Intent(context, DypsterWidget::class.java).setAction(TOGGLE),
                    PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
                setOnClickPendingIntent(R.id.widget_btn, toggle)
                setOnClickPendingIntent(R.id.widget_root, PendingIntent.getActivity(context, 1,
                    Intent(context, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE))
            }
            manager.updateAppWidget(ids, views)
        }

        /** Общая логика для виджета и плитки. false — нужно открыть приложение (нет ключа или разрешения). */
        fun toggle(context: Context): Boolean {
            val phase = ConnectorState.state.value.phase
            if (phase == ConnectionPhase.CONNECTED || phase == ConnectionPhase.CONNECTING) {
                context.startService(Intent(context, ConnectorVpnService::class.java).setAction(ConnectorVpnService.STOP))
                return true
            }
            val id = runCatching { ClientStore(context).selectedId() }.getOrDefault("")
            if (id.isBlank() || VpnService.prepare(context) != null) {
                context.startActivity(Intent(context, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
                return false
            }
            ContextCompat.startForegroundService(context, Intent(context, ConnectorVpnService::class.java)
                .setAction(ConnectorVpnService.CONNECT).putExtra(ConnectorVpnService.CLIENT_ID, id))
            return true
        }
    }
}
