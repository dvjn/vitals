package dev.dvjn.vitals.health

import dev.dvjn.vitals.api.DeletedRecord
import dev.dvjn.vitals.api.UploadRecord
import dev.dvjn.vitals.api.json
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class BatchesTest {
    private fun record(i: Int, padding: Int = 0) = UploadRecord(
        kind = "steps",
        id = "id-$i",
        recordedAt = "2026-03-01T08:00:00Z",
        record = buildJsonObject { put("pad", JsonPrimitive("x".repeat(padding))) },
    )

    @Test
    fun `nothing to send makes no batch`() {
        assertEquals(emptyList<Batch>(), batches(emptyList(), emptyList()))
    }

    @Test
    fun `splits by count`() {
        val out = batches((1..25).map { record(it) }, (1..5).map { DeletedRecord("steps", "d$it") }, maxItems = 10)
        assertEquals(listOf(10, 10, 5), out.map { it.records })
        assertEquals(listOf(0, 0, 5), out.map { it.deletions })
        assertTrue(out.all { it.records + it.deletions <= 10 })
    }

    @Test
    fun `splits by size, and a record too big alone gets a batch of its own`() {
        val out = batches(listOf(record(1, 100), record(2, 5_000), record(3, 100), record(4, 100)), emptyList(), maxBytes = 1_000)
        assertEquals(listOf(1, 1, 2), out.map { it.records })
        assertTrue(out.last().body.toByteArray().size <= 1_000)
    }

    @Test
    fun `the body is the sync API's shape, records before deletions`() {
        val out = batches(listOf(record(1)), listOf(DeletedRecord("heart_rate", "gone")))
        val body = json.parseToJsonElement(out.single().body).jsonObject
        val r = body["records"]!!.jsonArray.single().jsonObject
        assertEquals("steps", r["kind"]!!.jsonPrimitive.content)
        assertEquals("id-1", r["id"]!!.jsonPrimitive.content)
        assertEquals("2026-03-01T08:00:00Z", r["recorded_at"]!!.jsonPrimitive.content)
        val d = body["deleted"]!!.jsonArray.single().jsonObject
        assertEquals("heart_rate", d["kind"]!!.jsonPrimitive.content)
        assertEquals("gone", d["id"]!!.jsonPrimitive.content)
    }
}
