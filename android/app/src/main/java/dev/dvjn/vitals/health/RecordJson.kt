package dev.dvjn.vitals.health

import android.annotation.SuppressLint
import androidx.health.connect.client.records.ActiveCaloriesBurnedRecord
import androidx.health.connect.client.records.BasalMetabolicRateRecord
import androidx.health.connect.client.records.BloodGlucoseRecord
import androidx.health.connect.client.records.BloodPressureRecord
import androidx.health.connect.client.records.BodyFatRecord
import androidx.health.connect.client.records.BodyTemperatureMeasurementLocation
import androidx.health.connect.client.records.BodyTemperatureRecord
import androidx.health.connect.client.records.BodyWaterMassRecord
import androidx.health.connect.client.records.BoneMassRecord
import androidx.health.connect.client.records.DistanceRecord
import androidx.health.connect.client.records.ElevationGainedRecord
import androidx.health.connect.client.records.ExerciseRouteResult
import androidx.health.connect.client.records.ExerciseSessionRecord
import androidx.health.connect.client.records.FloorsClimbedRecord
import androidx.health.connect.client.records.HeartRateRecord
import androidx.health.connect.client.records.HeartRateVariabilityRmssdRecord
import androidx.health.connect.client.records.HeightRecord
import androidx.health.connect.client.records.HydrationRecord
import androidx.health.connect.client.records.LeanBodyMassRecord
import androidx.health.connect.client.records.OxygenSaturationRecord
import androidx.health.connect.client.records.PowerRecord
import androidx.health.connect.client.records.Record
import androidx.health.connect.client.records.RespiratoryRateRecord
import androidx.health.connect.client.records.RestingHeartRateRecord
import androidx.health.connect.client.records.SkinTemperatureRecord
import androidx.health.connect.client.records.SleepSessionRecord
import androidx.health.connect.client.records.SpeedRecord
import androidx.health.connect.client.records.StepsRecord
import androidx.health.connect.client.records.TotalCaloriesBurnedRecord
import androidx.health.connect.client.records.Vo2MaxRecord
import androidx.health.connect.client.records.WeightRecord
import androidx.health.connect.client.records.metadata.Metadata
import androidx.health.connect.client.units.Energy
import androidx.health.connect.client.units.Length
import androidx.health.connect.client.units.Mass
import androidx.health.connect.client.units.Temperature
import dev.dvjn.vitals.api.UploadRecord
import java.time.Instant
import java.time.ZoneOffset
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonObjectBuilder
import kotlinx.serialization.json.addJsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import kotlinx.serialization.json.putJsonArray
import kotlinx.serialization.json.putJsonObject

/**
 * A record as the sync API takes it: its kind, its Health Connect ID, when it
 * was recorded (an instant record's time, an interval's start) and every field
 * the record holds, metadata included. Null for a type the app doesn't read.
 */
fun Record.toUpload(): UploadRecord? {
    val type = recordTypeOf(this) ?: return null
    return UploadRecord(
        kind = type.kind,
        id = metadata.id,
        recordedAt = recordedAt().toString(),
        record = toJson(),
    )
}

fun Record.recordedAt(): Instant = when (val t = timing()) {
    is Timing.At -> t.time
    is Timing.Span -> t.start
}

fun Record.toJson(): JsonObject = buildJsonObject {
    when (val t = timing()) {
        is Timing.At -> {
            put("time", t.time.toString())
            zone("zoneOffset", t.zone)
        }
        is Timing.Span -> {
            put("startTime", t.start.toString())
            zone("startZoneOffset", t.startZone)
            put("endTime", t.end.toString())
            zone("endZoneOffset", t.endZone)
        }
    }
    fields(this@toJson)
    put("metadata", metadata.toJson())
}

/** When a record was taken: at an instant, or over an interval. */
private sealed interface Timing {
    data class At(val time: Instant, val zone: ZoneOffset?) : Timing
    data class Span(val start: Instant, val startZone: ZoneOffset?, val end: Instant, val endZone: ZoneOffset?) : Timing
}

private fun Record.timing(): Timing = when (this) {
    is HeartRateRecord -> Timing.Span(startTime, startZoneOffset, endTime, endZoneOffset)
    is StepsRecord -> Timing.Span(startTime, startZoneOffset, endTime, endZoneOffset)
    is DistanceRecord -> Timing.Span(startTime, startZoneOffset, endTime, endZoneOffset)
    is FloorsClimbedRecord -> Timing.Span(startTime, startZoneOffset, endTime, endZoneOffset)
    is ElevationGainedRecord -> Timing.Span(startTime, startZoneOffset, endTime, endZoneOffset)
    is SpeedRecord -> Timing.Span(startTime, startZoneOffset, endTime, endZoneOffset)
    is PowerRecord -> Timing.Span(startTime, startZoneOffset, endTime, endZoneOffset)
    is ActiveCaloriesBurnedRecord -> Timing.Span(startTime, startZoneOffset, endTime, endZoneOffset)
    is TotalCaloriesBurnedRecord -> Timing.Span(startTime, startZoneOffset, endTime, endZoneOffset)
    is SleepSessionRecord -> Timing.Span(startTime, startZoneOffset, endTime, endZoneOffset)
    is ExerciseSessionRecord -> Timing.Span(startTime, startZoneOffset, endTime, endZoneOffset)
    is SkinTemperatureRecord -> Timing.Span(startTime, startZoneOffset, endTime, endZoneOffset)
    is HydrationRecord -> Timing.Span(startTime, startZoneOffset, endTime, endZoneOffset)
    is HeartRateVariabilityRmssdRecord -> Timing.At(time, zoneOffset)
    is RestingHeartRateRecord -> Timing.At(time, zoneOffset)
    is BasalMetabolicRateRecord -> Timing.At(time, zoneOffset)
    is OxygenSaturationRecord -> Timing.At(time, zoneOffset)
    is RespiratoryRateRecord -> Timing.At(time, zoneOffset)
    is BodyTemperatureRecord -> Timing.At(time, zoneOffset)
    is Vo2MaxRecord -> Timing.At(time, zoneOffset)
    is WeightRecord -> Timing.At(time, zoneOffset)
    is HeightRecord -> Timing.At(time, zoneOffset)
    is BodyFatRecord -> Timing.At(time, zoneOffset)
    is LeanBodyMassRecord -> Timing.At(time, zoneOffset)
    is BoneMassRecord -> Timing.At(time, zoneOffset)
    is BodyWaterMassRecord -> Timing.At(time, zoneOffset)
    is BloodPressureRecord -> Timing.At(time, zoneOffset)
    is BloodGlucoseRecord -> Timing.At(time, zoneOffset)
    else -> error("${this::class.simpleName} isn't a type the app reads")
}

@SuppressLint("RestrictedApi")
private fun JsonObjectBuilder.fields(record: Record) {
    when (record) {
        is HeartRateRecord -> putJsonArray("samples") {
            record.samples.forEach { s ->
                addJsonObject {
                    put("time", s.time.toString())
                    put("beatsPerMinute", s.beatsPerMinute)
                }
            }
        }
        is HeartRateVariabilityRmssdRecord -> put("heartRateVariabilityMillis", record.heartRateVariabilityMillis)
        is RestingHeartRateRecord -> put("beatsPerMinute", record.beatsPerMinute)
        is StepsRecord -> put("count", record.count)
        is DistanceRecord -> length("distance", record.distance)
        is FloorsClimbedRecord -> put("floors", record.floors)
        is ElevationGainedRecord -> length("elevation", record.elevation)
        is SpeedRecord -> putJsonArray("samples") {
            record.samples.forEach { s ->
                addJsonObject {
                    put("time", s.time.toString())
                    putJsonObject("speed") { put("metersPerSecond", s.speed.inMetersPerSecond) }
                }
            }
        }
        is PowerRecord -> putJsonArray("samples") {
            record.samples.forEach { s ->
                addJsonObject {
                    put("time", s.time.toString())
                    putJsonObject("power") { put("watts", s.power.inWatts) }
                }
            }
        }
        is ActiveCaloriesBurnedRecord -> energy("energy", record.energy)
        is TotalCaloriesBurnedRecord -> energy("energy", record.energy)
        is BasalMetabolicRateRecord ->
            putJsonObject("basalMetabolicRate") { put("kilocaloriesPerDay", record.basalMetabolicRate.inKilocaloriesPerDay) }
        is SleepSessionRecord -> {
            record.title?.let { put("title", it) }
            record.notes?.let { put("notes", it) }
            putJsonArray("stages") {
                record.stages.forEach { s ->
                    addJsonObject {
                        put("startTime", s.startTime.toString())
                        put("endTime", s.endTime.toString())
                        put("stage", s.stage)
                        put("stageName", SleepSessionRecord.STAGE_TYPE_INT_TO_STRING_MAP[s.stage] ?: "unknown")
                    }
                }
            }
        }
        is ExerciseSessionRecord -> {
            put("exerciseType", record.exerciseType)
            put("exerciseTypeName", ExerciseSessionRecord.EXERCISE_TYPE_INT_TO_STRING_MAP[record.exerciseType] ?: "other_workout")
            record.title?.let { put("title", it) }
            record.notes?.let { put("notes", it) }
            putJsonArray("segments") {
                record.segments.forEach { s ->
                    addJsonObject {
                        put("startTime", s.startTime.toString())
                        put("endTime", s.endTime.toString())
                        put("segmentType", s.segmentType)
                        put("repetitions", s.repetitions)
                    }
                }
            }
            putJsonArray("laps") {
                record.laps.forEach { l ->
                    addJsonObject {
                        put("startTime", l.startTime.toString())
                        put("endTime", l.endTime.toString())
                        l.length?.let { length("length", it) }
                    }
                }
            }
            // A route is read only with the person's consent per session, in the foreground.
            put(
                "exerciseRoute",
                when (record.exerciseRouteResult) {
                    is ExerciseRouteResult.Data -> "data"
                    is ExerciseRouteResult.ConsentRequired -> "consent_required"
                    else -> "none"
                },
            )
            record.plannedExerciseSessionId?.let { put("plannedExerciseSessionId", it) }
        }
        is OxygenSaturationRecord -> put("percentage", record.percentage.value)
        is RespiratoryRateRecord -> put("rate", record.rate)
        is BodyTemperatureRecord -> {
            temperature("temperature", record.temperature)
            put("measurementLocation", record.measurementLocation)
            put(
                "measurementLocationName",
                BodyTemperatureMeasurementLocation.MEASUREMENT_LOCATION_INT_TO_STRING_MAP[record.measurementLocation] ?: "unknown",
            )
        }
        is SkinTemperatureRecord -> {
            record.baseline?.let { temperature("baseline", it) }
            put("measurementLocation", record.measurementLocation)
            putJsonArray("deltas") {
                record.deltas.forEach { d ->
                    addJsonObject {
                        put("time", d.time.toString())
                        putJsonObject("delta") { put("celsius", d.delta.inCelsius) }
                    }
                }
            }
        }
        is Vo2MaxRecord -> {
            put("vo2MillilitersPerMinuteKilogram", record.vo2MillilitersPerMinuteKilogram)
            put("measurementMethod", record.measurementMethod)
            put("measurementMethodName", Vo2MaxRecord.MEASUREMENT_METHOD_INT_TO_STRING_MAP[record.measurementMethod] ?: "other")
        }
        is WeightRecord -> mass("weight", record.weight)
        is HeightRecord -> length("height", record.height)
        is BodyFatRecord -> put("percentage", record.percentage.value)
        is LeanBodyMassRecord -> mass("mass", record.mass)
        is BoneMassRecord -> mass("mass", record.mass)
        is BodyWaterMassRecord -> mass("mass", record.mass)
        is BloodPressureRecord -> {
            putJsonObject("systolic") { put("millimetersOfMercury", record.systolic.inMillimetersOfMercury) }
            putJsonObject("diastolic") { put("millimetersOfMercury", record.diastolic.inMillimetersOfMercury) }
            put("bodyPosition", record.bodyPosition)
            put("measurementLocation", record.measurementLocation)
        }
        is BloodGlucoseRecord -> {
            putJsonObject("level") { put("millimolesPerLiter", record.level.inMillimolesPerLiter) }
            put("specimenSource", record.specimenSource)
            put("mealType", record.mealType)
            put("relationToMeal", record.relationToMeal)
        }
        is HydrationRecord -> putJsonObject("volume") { put("liters", record.volume.inLiters) }
        else -> Unit
    }
}

fun Metadata.toJson(): JsonObject = buildJsonObject {
    put("id", id)
    putJsonObject("dataOrigin") { put("packageName", dataOrigin.packageName) }
    put("lastModifiedTime", lastModifiedTime.toString())
    clientRecordId?.let { put("clientRecordId", it) }
    put("clientRecordVersion", clientRecordVersion)
    put("recordingMethod", recordingMethod)
    device?.let { d ->
        putJsonObject("device") {
            d.manufacturer?.let { put("manufacturer", it) }
            d.model?.let { put("model", it) }
            put("type", d.type)
        }
    }
}

private fun JsonObjectBuilder.zone(key: String, offset: ZoneOffset?) {
    offset?.let { put(key, it.id) }
}

private fun JsonObjectBuilder.length(key: String, v: Length) = putJsonObject(key) { put("meters", v.inMeters) }

private fun JsonObjectBuilder.energy(key: String, v: Energy) = putJsonObject(key) { put("kilocalories", v.inKilocalories) }

private fun JsonObjectBuilder.mass(key: String, v: Mass) = putJsonObject(key) { put("kilograms", v.inKilograms) }

private fun JsonObjectBuilder.temperature(key: String, v: Temperature) = putJsonObject(key) { put("celsius", v.inCelsius) }
