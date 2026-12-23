package dev.dvjn.vitals.sync

import android.app.ActivityManager
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import androidx.core.app.NotificationCompat
import androidx.work.BackoffPolicy
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.ForegroundInfo
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.OutOfQuotaPolicy
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import androidx.work.workDataOf
import dev.dvjn.vitals.MainActivity
import dev.dvjn.vitals.R
import dev.dvjn.vitals.VitalsApp
import dev.dvjn.vitals.auth.SignedOutException
import dev.dvjn.vitals.diagnostics.Breadcrumbs
import dev.dvjn.vitals.diagnostics.Reporter
import dev.dvjn.vitals.health.RECORD_TYPES
import dev.dvjn.vitals.ui.formatCount
import dev.dvjn.vitals.ui.formatDay
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.launch

/**
 * Every sync runs here, under WorkManager: the periodic one, and the one Sync
 * Now and granting access ask for. A run the person asked for, or one with
 * history still to send, becomes a `dataSync` foreground service with a
 * notification of its progress, so it carries on with the screen off or the
 * app closed; WorkManager starts it again after the process dies, and it
 * resumes where it got to. When Android won't let a foreground service start
 * (from the background, or once the day's `dataSync` time is spent) the run
 * goes on as ordinary background work, a few minutes at a time.
 *
 * A run the system stops is reported as a diagnostic `log`, with the reason.
 */
class SyncWorker(context: Context, params: WorkerParameters) : CoroutineWorker(context, params) {
    override suspend fun doWork(): Result {
        val container = (applicationContext as VitalsApp).container
        val asked = inputData.getBoolean(ASKED, false)
        return try {
            val long = asked || historyPending(container.syncState.state.value)
            val foreground = long && goForeground()
            Breadcrumbs.add("sync worker: asked=$asked attempt=$runAttemptCount foreground=$foreground")
            val outcome = coroutineScope {
                val notifier = if (foreground) launch { showProgress(container.sync) } else null
                try {
                    container.sync.run(background = !visible())
                } finally {
                    notifier?.cancel()
                }
            }
            when {
                outcome is SyncOutcome.Failed && outcome.retry && runAttemptCount < MAX_ATTEMPTS -> Result.retry()
                else -> Result.success()
            }
        } catch (_: SignedOutException) {
            Result.success()
        } catch (e: CancellationException) {
            val reason = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) stopReason else -1
            Reporter.log("Sync stopped before it finished: ${stopReasonName(reason)} (stop reason $reason), asked=$asked, attempt=$runAttemptCount", "sync worker")
            throw e
        } catch (e: Throwable) {
            Reporter.error(e, "sync worker")
            Result.retry()
        }
    }

    /** What Android shows for expedited work before Android 12. */
    override suspend fun getForegroundInfo(): ForegroundInfo = foregroundInfo(null)

    private suspend fun goForeground(): Boolean = try {
        setForeground(foregroundInfo(null))
        true
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        // Android 12 and newer refuse a foreground service started from the background.
        Breadcrumbs.add("sync runs without a foreground service: $e")
        false
    }

    private suspend fun showProgress(sync: HealthSync) {
        val manager = applicationContext.getSystemService(NotificationManager::class.java)
        sync.progress.collectLatest { p ->
            if (p != null) {
                manager.notify(NOTIFICATION, notification(p))
                delay(1_000)
            }
        }
    }

    private fun foregroundInfo(p: SyncProgress?): ForegroundInfo =
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            ForegroundInfo(NOTIFICATION, notification(p), ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)
        } else {
            ForegroundInfo(NOTIFICATION, notification(p))
        }

    private fun notification(p: SyncProgress?): Notification {
        val context = applicationContext
        val manager = context.getSystemService(NotificationManager::class.java)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O && manager.getNotificationChannel(CHANNEL) == null) {
            manager.createNotificationChannel(
                NotificationChannel(CHANNEL, "Sync", NotificationManager.IMPORTANCE_LOW).apply {
                    description = "Shows a sync while it sends Health Connect records."
                    setShowBadge(false)
                },
            )
        }
        val open = PendingIntent.getActivity(
            context, 0,
            Intent(context, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )
        val history = p?.label?.endsWith("history") == true
        return NotificationCompat.Builder(context, CHANNEL)
            .setSmallIcon(R.drawable.ic_stat_sync)
            .setContentTitle(
                when {
                    p == null || p.label.isBlank() -> "Syncing Health Connect"
                    history -> "Sending history · ${p.label.substringBefore(": ")}"
                    else -> "Syncing · ${p.label.substringBefore(": ")}"
                },
            )
            .setContentText(
                p?.let {
                    listOfNotNull(
                        it.reached?.let { day -> "Back to ${formatDay(day)}" },
                        "${formatCount(it.sentThisRun, "record")} sent",
                    ).joinToString(" · ")
                },
            )
            .setProgress(p?.steps ?: 0, p?.step ?: 0, p == null || p.steps == 0)
            .setContentIntent(open)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setCategory(NotificationCompat.CATEGORY_PROGRESS)
            .setForegroundServiceBehavior(NotificationCompat.FOREGROUND_SERVICE_IMMEDIATE)
            .build()
    }

    /** Whether the app is on screen, where Health Connect can be read without background access. */
    private fun visible(): Boolean {
        val state = ActivityManager.RunningAppProcessInfo()
        ActivityManager.getMyMemoryState(state)
        return state.importance == ActivityManager.RunningAppProcessInfo.IMPORTANCE_FOREGROUND
    }

    companion object {
        private const val PERIODIC = "health-connect-sync"
        private const val NOW = "health-connect-sync-now"
        private const val ASKED = "asked"
        private const val CHANNEL = "sync"
        private const val NOTIFICATION = 1
        private const val MAX_ATTEMPTS = 8

        /** Runs the sync every [minutes] (WorkManager's least is 15) while online and the battery isn't low. */
        fun schedule(context: Context, minutes: Long) {
            val request = PeriodicWorkRequestBuilder<SyncWorker>(minutes.coerceAtLeast(15), TimeUnit.MINUTES)
                .setConstraints(
                    Constraints.Builder()
                        .setRequiredNetworkType(NetworkType.CONNECTED)
                        .setRequiresBatteryNotLow(true)
                        .build(),
                )
                .build()
            WorkManager.getInstance(context).enqueueUniquePeriodicWork(PERIODIC, ExistingPeriodicWorkPolicy.UPDATE, request)
        }

        /**
         * Runs the sync at once, as the person asked, replacing a run of this
         * kind that waits to retry. A run that fails for a passing reason is
         * tried again, backing off from 30 seconds.
         */
        fun runNow(context: Context) {
            val request = OneTimeWorkRequestBuilder<SyncWorker>()
                .setExpedited(OutOfQuotaPolicy.RUN_AS_NON_EXPEDITED_WORK_REQUEST)
                .setInputData(workDataOf(ASKED to true))
                .setBackoffCriteria(BackoffPolicy.EXPONENTIAL, 30, TimeUnit.SECONDS)
                .build()
            WorkManager.getInstance(context).enqueueUniqueWork(NOW, ExistingWorkPolicy.REPLACE, request)
        }

        fun cancel(context: Context) {
            WorkManager.getInstance(context).cancelUniqueWork(PERIODIC)
            WorkManager.getInstance(context).cancelUniqueWork(NOW)
        }

        /** Whether some record type's history hasn't all been sent: a backfill is under way, or yet to start. */
        private fun historyPending(state: SyncState): Boolean =
            RECORD_TYPES.none { state.kinds[it.kind] != null } || state.kinds.values.any { it.changesToken == null }

        private fun stopReasonName(reason: Int): String = when (reason) {
            -1, -512 -> "unknown"
            -256 -> "not stopped"
            -128 -> "foreground service timed out"
            1 -> "cancelled by the app"
            2 -> "preempted"
            3 -> "timed out"
            4 -> "device state"
            5 -> "battery not low no longer met"
            6 -> "charging no longer met"
            7 -> "connectivity lost"
            8 -> "device idle no longer met"
            9 -> "storage not low no longer met"
            10 -> "quota spent"
            11 -> "background restriction"
            12 -> "app standby"
            13 -> "stopped by the user"
            14 -> "system processing"
            15 -> "estimated run time changed"
            else -> "other"
        }
    }
}
