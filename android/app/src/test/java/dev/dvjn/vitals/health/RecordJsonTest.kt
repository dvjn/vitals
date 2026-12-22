package dev.dvjn.vitals.health

import androidx.health.connect.client.records.ExerciseSessionRecord
import androidx.health.connect.client.records.HeartRateRecord
import androidx.health.connect.client.records.MenstruationFlowRecord
import androidx.health.connect.client.records.SleepSessionRecord
import androidx.health.connect.client.records.StepsRecord
import androidx.health.connect.client.records.WeightRecord
import androidx.health.connect.client.records.metadata.DataOrigin
import androidx.health.connect.client.records.metadata.Device
import androidx.health.connect.client.records.metadata.Metadata
import androidx.health.connect.client.units.Mass
import java.time.Instant
import java.time.ZoneOffset
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.double
import kotlinx.serialization.json.int
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.long
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class RecordJsonTest {
    private val start = Instant.parse("2026-03-01T08:00:00Z")
    private val end = Instant.parse("2026-03-01T09:00:00Z")
    private val plus1 = ZoneOffset.ofHours(1)
    private val watch = Device(manufacturer = "Google", model = "Fitbit Air", type = Device.TYPE_WATCH)

    /** Metadata as Health Connect hands it back on a read, with the origin and modified time it sets. */
    private fun read(id: String): Metadata =
        Metadata::class.java.getDeclaredConstructor(
            Int::class.java, String::class.java, DataOrigin::class.java, Instant::class.java,
            String::class.java, Long::class.java, Device::class.java,
        ).newInstance(
            Metadata.RECORDING_METHOD_AUTOMATICALLY_RECORDED, id, DataOrigin("com.google.android.apps.fitness"),
            Instant.parse("2026-03-01T09:05:00Z"), "client-1", 3L, watch,
        )

    private fun JsonObject.str(key: String) = this[key]!!.jsonPrimitive.content

    @Test
    fun `kinds are the record type names in snake case`() {
        RECORD_TYPES.forEach { t ->
            val fromName = t.type.simpleName!!.removeSuffix("Record")
                .replace(Regex("([a-z0-9])([A-Z])"), "$1_$2").lowercase()
            assertEquals(fromName, t.kind)
            assertTrue(t.kind.matches(Regex("^[a-z][a-z0-9_]{0,63}$")))
        }
        assertEquals(RECORD_TYPES.size, RECORD_TYPES.map { it.kind }.toSet().size)
    }

    @Test
    fun `a heart rate series keeps its samples, times, offsets and metadata`() {
        val r = HeartRateRecord(
            start, plus1, end, plus1,
            listOf(HeartRateRecord.Sample(start, 61), HeartRateRecord.Sample(start.plusSeconds(60), 64)),
            read("hr-1"),
        )
        val up = r.toUpload()!!
        assertEquals("heart_rate", up.kind)
        assertEquals("hr-1", up.id)
        assertEquals("2026-03-01T08:00:00Z", up.recordedAt)
        val j = up.record
        assertEquals("2026-03-01T08:00:00Z", j.str("startTime"))
        assertEquals("2026-03-01T09:00:00Z", j.str("endTime"))
        assertEquals("+01:00", j.str("startZoneOffset"))
        val samples = j["samples"]!!.jsonArray
        assertEquals(2, samples.size)
        assertEquals(64, samples[1].jsonObject["beatsPerMinute"]!!.jsonPrimitive.int)
        assertEquals("2026-03-01T08:01:00Z", samples[1].jsonObject.str("time"))

        val m = j["metadata"]!!.jsonObject
        assertEquals("hr-1", m.str("id"))
        assertEquals("com.google.android.apps.fitness", m["dataOrigin"]!!.jsonObject.str("packageName"))
        assertEquals("2026-03-01T09:05:00Z", m.str("lastModifiedTime"))
        assertEquals("client-1", m.str("clientRecordId"))
        assertEquals(3L, m["clientRecordVersion"]!!.jsonPrimitive.long)
        assertEquals(Metadata.RECORDING_METHOD_AUTOMATICALLY_RECORDED, m["recordingMethod"]!!.jsonPrimitive.int)
        val d = m["device"]!!.jsonObject
        assertEquals("Fitbit Air", d.str("model"))
        assertEquals(Device.TYPE_WATCH, d["type"]!!.jsonPrimitive.int)
    }

    @Test
    fun `an instant record is recorded at its time`() {
        val up = WeightRecord(start, null, Mass.kilograms(72.5), read("w-1")).toUpload()!!
        assertEquals("weight", up.kind)
        assertEquals("2026-03-01T08:00:00Z", up.recordedAt)
        assertEquals("2026-03-01T08:00:00Z", up.record.str("time"))
        assertFalse("zoneOffset" in up.record)
        assertEquals(72.5, up.record["weight"]!!.jsonObject["kilograms"]!!.jsonPrimitive.double, 1e-9)
    }

    @Test
    fun `steps keep their count over the interval`() {
        val up = StepsRecord(start, null, end, null, 1234, read("s-1")).toUpload()!!
        assertEquals("steps", up.kind)
        assertEquals(1234L, up.record["count"]!!.jsonPrimitive.long)
    }

    @Test
    fun `a sleep session keeps its stages, named`() {
        val r = SleepSessionRecord(
            start, null, end, null, read("sl-1"),
            stages = listOf(
                SleepSessionRecord.Stage(start, start.plusSeconds(1800), SleepSessionRecord.STAGE_TYPE_DEEP),
                SleepSessionRecord.Stage(start.plusSeconds(1800), end, SleepSessionRecord.STAGE_TYPE_REM),
            ),
        )
        val stages = r.toUpload()!!.record["stages"]!!.jsonArray.map { it.jsonObject }
        assertEquals(listOf("deep", "rem"), stages.map { it.str("stageName") })
        assertEquals(SleepSessionRecord.STAGE_TYPE_DEEP, stages[0]["stage"]!!.jsonPrimitive.int)
    }

    @Test
    fun `an exercise session names its type and says whether it has a route`() {
        val r = ExerciseSessionRecord(start, null, end, null, read("ex-1"), ExerciseSessionRecord.EXERCISE_TYPE_RUNNING, title = "Run")
        val j = r.toUpload()!!.record
        assertEquals("exercise_session", r.toUpload()!!.kind)
        assertEquals("running", j.str("exerciseTypeName"))
        assertEquals("Run", j.str("title"))
        assertEquals("none", j.str("exerciseRoute"))
    }

    @Test
    fun `a type the app doesn't read isn't sent`() {
        val r = MenstruationFlowRecord(start, null, read("m-1"))
        assertEquals(null, r.toUpload())
    }
}
