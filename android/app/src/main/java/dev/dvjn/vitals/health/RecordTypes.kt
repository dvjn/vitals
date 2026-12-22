package dev.dvjn.vitals.health

import androidx.health.connect.client.HealthConnectFeatures
import androidx.health.connect.client.permission.HealthPermission
import androidx.health.connect.client.records.ActiveCaloriesBurnedRecord
import androidx.health.connect.client.records.BasalMetabolicRateRecord
import androidx.health.connect.client.records.BloodGlucoseRecord
import androidx.health.connect.client.records.BloodPressureRecord
import androidx.health.connect.client.records.BodyFatRecord
import androidx.health.connect.client.records.BodyTemperatureRecord
import androidx.health.connect.client.records.BodyWaterMassRecord
import androidx.health.connect.client.records.BoneMassRecord
import androidx.health.connect.client.records.DistanceRecord
import androidx.health.connect.client.records.ElevationGainedRecord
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
import kotlin.reflect.KClass

/**
 * A Health Connect record type the app reads: its kind on the server (the type's
 * name in snake case, without `Record`) and the feature it needs, if any.
 */
data class RecordType(
    val kind: String,
    val label: String,
    val type: KClass<out Record>,
    val feature: Int? = null,
) {
    val readPermission: String get() = HealthPermission.getReadPermission(type)
}

val RECORD_TYPES: List<RecordType> = listOf(
    RecordType("heart_rate", "Heart rate", HeartRateRecord::class),
    RecordType("heart_rate_variability_rmssd", "Heart rate variability", HeartRateVariabilityRmssdRecord::class),
    RecordType("resting_heart_rate", "Resting heart rate", RestingHeartRateRecord::class),
    RecordType("steps", "Steps", StepsRecord::class),
    RecordType("distance", "Distance", DistanceRecord::class),
    RecordType("floors_climbed", "Floors climbed", FloorsClimbedRecord::class),
    RecordType("elevation_gained", "Elevation gained", ElevationGainedRecord::class),
    RecordType("speed", "Speed", SpeedRecord::class),
    RecordType("power", "Power", PowerRecord::class),
    RecordType("active_calories_burned", "Active calories", ActiveCaloriesBurnedRecord::class),
    RecordType("total_calories_burned", "Total calories", TotalCaloriesBurnedRecord::class),
    RecordType("basal_metabolic_rate", "Basal metabolic rate", BasalMetabolicRateRecord::class),
    RecordType("sleep_session", "Sleep", SleepSessionRecord::class),
    RecordType("exercise_session", "Exercise", ExerciseSessionRecord::class),
    RecordType("oxygen_saturation", "Oxygen saturation", OxygenSaturationRecord::class),
    RecordType("respiratory_rate", "Respiratory rate", RespiratoryRateRecord::class),
    RecordType("body_temperature", "Body temperature", BodyTemperatureRecord::class),
    RecordType(
        "skin_temperature", "Skin temperature", SkinTemperatureRecord::class,
        feature = HealthConnectFeatures.FEATURE_SKIN_TEMPERATURE,
    ),
    RecordType("vo2_max", "VO2 max", Vo2MaxRecord::class),
    RecordType("weight", "Weight", WeightRecord::class),
    RecordType("height", "Height", HeightRecord::class),
    RecordType("body_fat", "Body fat", BodyFatRecord::class),
    RecordType("lean_body_mass", "Lean body mass", LeanBodyMassRecord::class),
    RecordType("bone_mass", "Bone mass", BoneMassRecord::class),
    RecordType("body_water_mass", "Body water mass", BodyWaterMassRecord::class),
    RecordType("blood_pressure", "Blood pressure", BloodPressureRecord::class),
    RecordType("blood_glucose", "Blood glucose", BloodGlucoseRecord::class),
    RecordType("hydration", "Hydration", HydrationRecord::class),
)

private val byClass: Map<KClass<out Record>, RecordType> = RECORD_TYPES.associateBy { it.type }

fun recordTypeOf(record: Record): RecordType? = byClass[record::class]

fun recordTypeOf(kind: String): RecordType? = RECORD_TYPES.firstOrNull { it.kind == kind }

/** Lets the app read history from before its first grant. */
const val HISTORY_PERMISSION = HealthPermission.PERMISSION_READ_HEALTH_DATA_HISTORY

/** Lets the periodic sync read while the app isn't in front. */
const val BACKGROUND_PERMISSION = HealthPermission.PERMISSION_READ_HEALTH_DATA_IN_BACKGROUND
