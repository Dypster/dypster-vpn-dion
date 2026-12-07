package com.prodject.vbridge.android

import android.app.job.JobInfo
import android.app.job.JobParameters
import android.app.job.JobScheduler
import android.app.job.JobService
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.net.VpnService
import androidx.core.content.ContextCompat

/**
 * Dypster: «Подключаться на мобильном интернете».
 * Чередуем две задачи планировщика: «на Wi-Fi» (сбрасывает ручное отключение и ждёт мобильный)
 * и «на мобильном» (включает VPN, если человек сам его не выключал, и снова ждёт Wi-Fi).
 */
class NetJobs : JobService() {
    override fun onStartJob(params: JobParameters): Boolean {
        val store = ClientStore(this)
        if (!store.flag("autoMobile")) return false
        when (params.jobId) {
            JOB_WIFI -> { store.setFlag("manualStop", false); schedule(this, JOB_MOBILE) }
            JOB_MOBILE -> {
                val phase = ConnectorState.state.value.phase
                val id = runCatching { store.selectedId() }.getOrDefault("")
                if (!store.flag("manualStop") && id.isNotBlank() && VpnService.prepare(this) == null &&
                    phase != ConnectionPhase.CONNECTED && phase != ConnectionPhase.CONNECTING) {
                    ContextCompat.startForegroundService(this, Intent(this, ConnectorVpnService::class.java)
                        .setAction(ConnectorVpnService.CONNECT).putExtra(ConnectorVpnService.CLIENT_ID, id))
                }
                schedule(this, JOB_WIFI)
            }
        }
        return false
    }

    override fun onStopJob(params: JobParameters): Boolean = false

    companion object {
        private const val JOB_WIFI = 7101
        private const val JOB_MOBILE = 7102

        private fun schedule(context: Context, id: Int) {
            val type = if (id == JOB_WIFI) JobInfo.NETWORK_TYPE_UNMETERED else JobInfo.NETWORK_TYPE_CELLULAR
            val job = JobInfo.Builder(id, ComponentName(context, NetJobs::class.java)).setRequiredNetworkType(type).setPersisted(true).build()
            runCatching { context.getSystemService(JobScheduler::class.java).schedule(job) }
        }

        /** Включить/выключить слежение за сетью. */
        fun apply(context: Context, enabled: Boolean) {
            val js = context.getSystemService(JobScheduler::class.java)
            js.cancel(JOB_WIFI); js.cancel(JOB_MOBILE)
            if (enabled) { schedule(context, JOB_WIFI); schedule(context, JOB_MOBILE) }
        }
    }
}
