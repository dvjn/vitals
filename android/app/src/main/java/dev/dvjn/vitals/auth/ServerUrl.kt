package dev.dvjn.vitals.auth

import okhttp3.HttpUrl.Companion.toHttpUrlOrNull

/**
 * The server's base URL from what the person typed: https unless they wrote
 * http, without a trailing slash, query or fragment. Null when it isn't a URL.
 */
fun normalizeServerUrl(input: String): String? {
    val trimmed = input.trim()
    if (trimmed.isEmpty()) return null
    val withScheme = when {
        "://" in trimmed -> trimmed
        trimmed.startsWith("http:", ignoreCase = true) || trimmed.startsWith("https:", ignoreCase = true) -> return null
        else -> "https://$trimmed"
    }
    val url = withScheme.toHttpUrlOrNull() ?: return null
    if (url.host.isEmpty()) return null
    return url.newBuilder().query(null).fragment(null).build().toString().trimEnd('/')
}
