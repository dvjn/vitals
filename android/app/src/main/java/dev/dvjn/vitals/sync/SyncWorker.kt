package dev.dvjn.vitals.sync

import android.content.Context
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.NetworkType
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import dev.dvjn.vitals.VitalsApp
import dev.dvjn.vitals.auth.SignedOutException
import dev.dvjn.vitals.diagnostics.Reporter
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CancellationException

/** The periodic background sync. */
class SyncWorker(context: Context, params: WorkerParameters) : CoroutineWorker(context, params) {
    override suspend fun doWork(): Result {
        val app = applicationContext as VitalsApp
        return try {
            when (val outcome = app.container.sync.run(background = true)) {
                is SyncOutcome.Failed -> if (outcome.retry) Result.retry() else Result.success()
                else -> Result.success()
            }
        } catch (_: SignedOutException) {
            Result.success()
        } catch (e: CancellationException) {
            throw e
        } catch (e: Throwable) {
            Reporter.error(e, "sync worker")
            Result.retry()
        }
    }

    companion object {
        private const val NAME = "health-connect-sync"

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
            WorkManager.getInstance(context).enqueueUniquePeriodicWork(NAME, ExistingPeriodicWorkPolicy.UPDATE, request)
        }

        fun cancel(context: Context) {
            WorkManager.getInstance(context).cancelUniqueWork(NAME)
        }
    }
}
