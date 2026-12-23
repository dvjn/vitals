package dev.dvjn.vitals.ui

import java.text.NumberFormat
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.format.DateTimeFormatter

private val time = DateTimeFormatter.ofPattern("HH:mm")
private val dateTime = DateTimeFormatter.ofPattern("d MMM, HH:mm")
private val day = DateTimeFormatter.ofPattern("d MMM yyyy")

/** An instant as the reader's clock has it: the time today, else the date and time. */
fun formatWhen(iso: String?, zone: ZoneId = ZoneId.systemDefault()): String {
    val at = iso?.let { runCatching { Instant.parse(it) }.getOrNull() } ?: return "Never"
    val local = at.atZone(zone)
    return if (local.toLocalDate() == LocalDate.now(zone)) "Today, ${time.format(local)}" else dateTime.format(local)
}

/** [formatWhen] inside a sentence: `today, 21:17`, `never`, `18 Dec, 12:45`. */
fun formatWhenInline(iso: String?): String = formatWhen(iso).replaceFirstChar { it.lowercase() }

/** The day of an instant or of a date (`2025-03-12…`), as `12 Mar 2025`; the text itself when it's neither. */
fun formatDay(iso: String, zone: ZoneId = ZoneId.systemDefault()): String =
    runCatching { day.format(Instant.parse(iso).atZone(zone)) }
        .recoverCatching { day.format(LocalDate.parse(iso.take(10))) }
        .getOrDefault(iso)

fun formatCount(n: Long): String = NumberFormat.getIntegerInstance().format(n)

/** A count with its noun: `1 record`, `2 records`. */
fun formatCount(n: Long, noun: String): String = "${formatCount(n)} $noun${if (n == 1L) "" else "s"}"
