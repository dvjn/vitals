package dev.dvjn.vitals.ui

import java.text.NumberFormat
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.format.DateTimeFormatter

private val time = DateTimeFormatter.ofPattern("HH:mm")
private val dateTime = DateTimeFormatter.ofPattern("d MMM, HH:mm")

/** An instant as the reader's clock has it: the time today, else the date and time. */
fun formatWhen(iso: String?, zone: ZoneId = ZoneId.systemDefault()): String {
    val at = iso?.let { runCatching { Instant.parse(it) }.getOrNull() } ?: return "Never"
    val local = at.atZone(zone)
    return if (local.toLocalDate() == LocalDate.now(zone)) "Today, ${time.format(local)}" else dateTime.format(local)
}

fun formatCount(n: Long): String = NumberFormat.getIntegerInstance().format(n)
