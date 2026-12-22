package dev.dvjn.vitals.api

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject

val json = Json {
    ignoreUnknownKeys = true
    explicitNulls = false
}

@Serializable
data class UploadRecord(
    val kind: String,
    val id: String,
    @SerialName("recorded_at") val recordedAt: String,
    val record: JsonObject,
)

@Serializable
data class DeletedRecord(val kind: String, val id: String)

/** What the server did with a batch. */
@Serializable
data class BatchResult(
    val created: Long = 0,
    val changed: Long = 0,
    val unchanged: Long = 0,
    val deleted: Long = 0,
) {
    operator fun plus(o: BatchResult) =
        BatchResult(created + o.created, changed + o.changed, unchanged + o.unchanged, deleted + o.deleted)
}

@Serializable
data class Connection(
    val provider: String,
    val name: String,
    val connected: Boolean,
    val status: String? = null,
    val syncing: Boolean = false,
    @SerialName("last_sync_at") val lastSyncAt: String? = null,
    @SerialName("last_error") val lastError: String? = null,
    @SerialName("link_url") val linkUrl: String,
)

@Serializable
data class ConnectionList(val connections: List<Connection>)

@Serializable
data class ApiMessage(val message: String? = null)
