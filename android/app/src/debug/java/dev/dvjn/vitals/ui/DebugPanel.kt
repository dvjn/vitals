package dev.dvjn.vitals.ui

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.health.connect.client.HealthConnectClient
import androidx.health.connect.client.PermissionController
import androidx.health.connect.client.permission.HealthPermission
import androidx.health.connect.client.records.DistanceRecord
import androidx.health.connect.client.records.ExerciseSessionRecord
import androidx.health.connect.client.records.HeartRateRecord
import androidx.health.connect.client.records.HeartRateVariabilityRmssdRecord
import androidx.health.connect.client.records.OxygenSaturationRecord
import androidx.health.connect.client.records.Record
import androidx.health.connect.client.records.RestingHeartRateRecord
import androidx.health.connect.client.records.SleepSessionRecord
import androidx.health.connect.client.records.StepsRecord
import androidx.health.connect.client.records.TotalCaloriesBurnedRecord
import androidx.health.connect.client.records.WeightRecord
import androidx.health.connect.client.records.metadata.Device
import androidx.health.connect.client.records.metadata.Metadata
import androidx.health.connect.client.units.Energy
import androidx.health.connect.client.units.Length
import androidx.health.connect.client.units.Mass
import androidx.health.connect.client.units.Percentage
import dev.dvjn.vitals.AppContainer
import dev.dvjn.vitals.ui.theme.BodyText
import dev.dvjn.vitals.ui.theme.LabelText
import dev.dvjn.vitals.ui.theme.Meta
import dev.dvjn.vitals.ui.theme.SecondaryButton
import dev.dvjn.vitals.ui.theme.VCard
import dev.dvjn.vitals.ui.theme.Vitals
import java.time.Duration
import java.time.Instant
import java.time.ZoneOffset
import java.time.temporal.ChronoUnit
import kotlinx.coroutines.launch

private val WRITE_TYPES = listOf(
    StepsRecord::class, HeartRateRecord::class, HeartRateVariabilityRmssdRecord::class, RestingHeartRateRecord::class,
    SleepSessionRecord::class, ExerciseSessionRecord::class, DistanceRecord::class, TotalCaloriesBurnedRecord::class,
    OxygenSaturationRecord::class, WeightRecord::class,
)

/** Days before today that get synthetic data: the last three, and two older ones beyond the first history window. */
private val SEED_DAYS = listOf(0L, 1L, 2L, 45L, 90L)

private val device = Device(manufacturer = "Vitals", model = "Seed", type = Device.TYPE_WATCH)

/** Debug-only tools: write synthetic records to Health Connect, then change or delete one. */
@Composable
fun DebugPanel(container: AppContainer) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var message by remember { mutableStateOf<String?>(null) }
    val permissions = WRITE_TYPES.map { HealthPermission.getWritePermission(it) }.toSet()

    fun act(block: suspend (HealthConnectClient) -> String) {
        scope.launch {
            message = try {
                block(HealthConnectClient.getOrCreate(context))
            } catch (e: Exception) {
                "Failed: ${e.message}"
            }
        }
    }

    val request = rememberLauncherForActivityResult(PermissionController.createRequestPermissionResultContract()) { granted ->
        if (granted.containsAll(permissions)) act { seed(it) } else message = "Write access wasn't allowed."
    }

    VCard {
        LabelText("Debug")
        BodyText("Writes synthetic records as this app, for testing the sync.", color = Vitals.colors.mute, style = Meta)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            SecondaryButton("Seed Data", onClick = {
                act { client ->
                    if (client.permissionController.getGrantedPermissions().containsAll(permissions)) {
                        seed(client)
                    } else {
                        request.launch(permissions)
                        "Asking for write access…"
                    }
                }
            })
            SecondaryButton("Change Steps", onClick = { act { changeLatestSteps(it) } })
            SecondaryButton("Delete Steps", onClick = { act { deleteLatestSteps(it) } })
        }
        message?.let { BodyText(it, style = Meta) }
    }
}

private fun metadata(id: String, version: Long = 1) = Metadata.autoRecorded(device, id, version)

private fun dayStart(daysAgo: Long): Instant = Instant.now().truncatedTo(ChronoUnit.DAYS).minus(Duration.ofDays(daysAgo))

private suspend fun seed(client: HealthConnectClient): String {
    val now = Instant.now()
    val records = mutableListOf<Record>()
    val utc = ZoneOffset.UTC
    for (d in SEED_DAYS) {
        val day = dayStart(d)
        for (h in 7..20) {
            val start = day.plus(Duration.ofHours(h.toLong()))
            if (start.isAfter(now.minus(Duration.ofHours(1)))) continue
            val end = start.plus(Duration.ofHours(1))
            records += StepsRecord(start, utc, end, utc, 300L + (h * 37 + d * 11) % 900, metadata("steps-$d-$h"))
            records += HeartRateRecord(
                start, utc, end, utc,
                (0 until 12).map { i -> HeartRateRecord.Sample(start.plus(Duration.ofMinutes(i * 5L)), 60L + (i * 7 + h) % 40) },
                metadata("hr-$d-$h"),
            )
            records += DistanceRecord(start, utc, end, utc, Length.meters(250.0 + h * 10), metadata("distance-$d-$h"))
            records += TotalCaloriesBurnedRecord(start, utc, end, utc, Energy.kilocalories(80.0 + h), metadata("calories-$d-$h"))
        }
        val sleepStart = day.minus(Duration.ofHours(1))
        val stages = listOf(
            SleepSessionRecord.STAGE_TYPE_LIGHT to 60L, SleepSessionRecord.STAGE_TYPE_DEEP to 90L,
            SleepSessionRecord.STAGE_TYPE_REM to 60L, SleepSessionRecord.STAGE_TYPE_LIGHT to 120L,
            SleepSessionRecord.STAGE_TYPE_AWAKE to 10L, SleepSessionRecord.STAGE_TYPE_REM to 80L,
        )
        var at = sleepStart
        val sleepStages = stages.map { (stage, minutes) ->
            SleepSessionRecord.Stage(at, at.plus(Duration.ofMinutes(minutes)), stage).also { at = it.endTime }
        }
        records += SleepSessionRecord(sleepStart, utc, at, utc, metadata("sleep-$d"), title = "Night", stages = sleepStages)
        val wake = at
        records += RestingHeartRateRecord(wake, utc, 52L + d % 5, metadata("rhr-$d"))
        records += HeartRateVariabilityRmssdRecord(wake, utc, 40.0 + d % 9, metadata("hrv-$d"))
        records += OxygenSaturationRecord(wake, utc, Percentage(96.0 + d % 3), metadata("spo2-$d"))
        records += WeightRecord(wake.plus(Duration.ofMinutes(30)), utc, Mass.kilograms(72.0 - d * 0.02), metadata("weight-$d"))
        val run = day.plus(Duration.ofHours(6))
        if (run.isBefore(now)) {
            records += ExerciseSessionRecord(
                run, utc, run.plus(Duration.ofMinutes(42)), utc, metadata("run-$d"),
                ExerciseSessionRecord.EXERCISE_TYPE_RUNNING, title = "Morning run",
            )
        }
    }
    records.chunked(500).forEach { client.insertRecords(it) }
    return "Wrote ${records.size} records over ${SEED_DAYS.size} days."
}

private suspend fun latestSeededSteps(client: HealthConnectClient): StepsRecord? {
    val response = client.readRecords(
        androidx.health.connect.client.request.ReadRecordsRequest(
            StepsRecord::class,
            androidx.health.connect.client.time.TimeRangeFilter.after(Instant.now().minus(Duration.ofDays(3))),
            ascendingOrder = false,
            pageSize = 1,
        ),
    )
    return response.records.firstOrNull()
}

private suspend fun changeLatestSteps(client: HealthConnectClient): String {
    val r = latestSeededSteps(client) ?: return "No steps to change."
    val id = r.metadata.clientRecordId ?: return "The latest steps aren't seeded."
    val next = StepsRecord(
        r.startTime, r.startZoneOffset, r.endTime, r.endZoneOffset, r.count + 1,
        metadata(id, r.metadata.clientRecordVersion + 1),
    )
    client.insertRecords(listOf(next))
    return "Changed ${r.metadata.id} to ${next.count} steps."
}

private suspend fun deleteLatestSteps(client: HealthConnectClient): String {
    val r = latestSeededSteps(client) ?: return "No steps to delete."
    client.deleteRecords(StepsRecord::class, listOf(r.metadata.id), emptyList())
    return "Deleted ${r.metadata.id}."
}

