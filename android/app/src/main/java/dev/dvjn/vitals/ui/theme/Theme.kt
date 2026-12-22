package dev.dvjn.vitals.ui.theme

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color

/** The web app's colour tokens, light and dark. */
@Immutable
data class VitalsColors(
    val bg: Color,
    val card: Color,
    val fg: Color,
    val mute: Color,
    val line: Color,
    val soft: Color,
    val accent: Color,
    val accentSoft: Color,
    val accentText: Color,
    val onAccent: Color,
    val danger: Color,
    val mark: Color,
)

val LightColors = VitalsColors(
    bg = Color(0xFFECEEEA),
    card = Color(0xFFFFFFFF),
    fg = Color(0xFF0A0B0D),
    mute = Color(0xFF5D636B),
    line = Color(0xFFD9DCD6),
    soft = Color(0xFFE4E7E1),
    accent = Color(0xFFC6F000),
    accentSoft = Color(0xFFEEF8C4),
    accentText = Color(0xFF4A6400),
    onAccent = Color(0xFF0A0B0D),
    danger = Color(0xFFD0102F),
    mark = Color(0xFF0A0B0D),
)

val DarkColors = VitalsColors(
    bg = Color(0xFF0A0B0D),
    card = Color(0xFF15171B),
    fg = Color(0xFFF5F6F7),
    mute = Color(0xFF8A909A),
    line = Color(0xFF262930),
    soft = Color(0xFF22252B),
    accent = Color(0xFFD4FF3A),
    accentSoft = Color(0xFF2A3310),
    accentText = Color(0xFFD4FF3A),
    onAccent = Color(0xFF0A0B0D),
    danger = Color(0xFFFF4D6A),
    mark = Color(0xFFD4FF3A),
)

val LocalColors = staticCompositionLocalOf { LightColors }

object Vitals {
    val colors: VitalsColors
        @Composable get() = LocalColors.current
}

@Composable
fun VitalsTheme(dark: Boolean = isSystemInDarkTheme(), content: @Composable () -> Unit) {
    val c = if (dark) DarkColors else LightColors
    val scheme = if (dark) {
        darkColorScheme(
            primary = c.accent, onPrimary = c.onAccent, background = c.bg, onBackground = c.fg,
            surface = c.card, onSurface = c.fg, onSurfaceVariant = c.mute, outline = c.line, error = c.danger,
        )
    } else {
        lightColorScheme(
            primary = c.fg, onPrimary = c.card, background = c.bg, onBackground = c.fg,
            surface = c.card, onSurface = c.fg, onSurfaceVariant = c.mute, outline = c.line, error = c.danger,
        )
    }
    CompositionLocalProvider(LocalColors provides c) {
        MaterialTheme(colorScheme = scheme, typography = Typography, content = content)
    }
}
