package dev.dvjn.vitals.ui.theme

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.ColorScheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance

private val Ink = Color(0xFF0A0B0D)
private val Volt = Color(0xFFC6F000)
private val VoltBright = Color(0xFFD4FF3A)
private val VoltText = Color(0xFF4A6400)

/**
 * The web app's colours as Material roles. Volt is `primary`, with near-black
 * on it, and fills the status card as `primaryContainer`; the tonal roles are
 * volt's quiet side; surfaces are the web's neutrals, cards a step off the
 * background.
 */
private val Light = lightColorScheme(
    primary = Volt,
    onPrimary = Ink,
    primaryContainer = Volt,
    onPrimaryContainer = Ink,
    inversePrimary = VoltBright,
    secondary = VoltText,
    onSecondary = Color.White,
    secondaryContainer = Color(0xFFE3F2A8),
    onSecondaryContainer = Color(0xFF1C2600),
    tertiary = VoltText,
    onTertiary = Color.White,
    tertiaryContainer = Color(0xFFE3F2A8),
    onTertiaryContainer = Color(0xFF1C2600),
    background = Color(0xFFECEEEA),
    onBackground = Ink,
    surface = Color(0xFFECEEEA),
    onSurface = Ink,
    surfaceVariant = Color(0xFFE4E7E1),
    onSurfaceVariant = Color(0xFF50565D),
    surfaceTint = Ink,
    inverseSurface = Color(0xFF15171B),
    inverseOnSurface = Color(0xFFF5F6F7),
    error = Color(0xFFD0102F),
    onError = Color.White,
    errorContainer = Color(0xFFFBDDE2),
    onErrorContainer = Color(0xFF5C0010),
    outline = Color(0xFF7A8088),
    outlineVariant = Color(0xFFD0D4CC),
    scrim = Color.Black,
    surfaceBright = Color(0xFFFFFFFF),
    surfaceDim = Color(0xFFD9DCD6),
    surfaceContainerLowest = Color(0xFFFFFFFF),
    surfaceContainerLow = Color(0xFFFFFFFF),
    surfaceContainer = Color(0xFFE4E7E1),
    surfaceContainerHigh = Color(0xFFF6F7F4),
    surfaceContainerHighest = Color(0xFFDFE2DC),
)

private val Dark = darkColorScheme(
    primary = VoltBright,
    onPrimary = Ink,
    primaryContainer = VoltBright,
    onPrimaryContainer = Ink,
    inversePrimary = VoltText,
    secondary = VoltBright,
    onSecondary = Ink,
    secondaryContainer = Color(0xFF2A3310),
    onSecondaryContainer = VoltBright,
    tertiary = VoltBright,
    onTertiary = Ink,
    tertiaryContainer = Color(0xFF2A3310),
    onTertiaryContainer = VoltBright,
    background = Ink,
    onBackground = Color(0xFFF5F6F7),
    surface = Ink,
    onSurface = Color(0xFFF5F6F7),
    surfaceVariant = Color(0xFF22252B),
    onSurfaceVariant = Color(0xFFA0A6B0),
    surfaceTint = Color(0xFFF5F6F7),
    inverseSurface = Color(0xFFF5F6F7),
    inverseOnSurface = Ink,
    error = Color(0xFFFF4D6A),
    onError = Ink,
    errorContainer = Color(0xFF3D1219),
    onErrorContainer = Color(0xFFFFC2CC),
    outline = Color(0xFF6B717A),
    outlineVariant = Color(0xFF2C3037),
    scrim = Color.Black,
    surfaceBright = Color(0xFF2C3037),
    surfaceDim = Ink,
    surfaceContainerLowest = Color(0xFF050607),
    surfaceContainerLow = Color(0xFF15171B),
    surfaceContainer = Color(0xFF1A1D22),
    surfaceContainerHigh = Color(0xFF1F2228),
    surfaceContainerHighest = Color(0xFF262930),
)

/**
 * Volt as text or a thin line on a surface: volt itself in the dark, and in
 * the light, where volt can't be read on the pale background, its dark green.
 */
val ColorScheme.accent: Color get() = if (surface.luminance() > 0.5f) VoltText else primary

@Composable
fun VitalsTheme(dark: Boolean = isSystemInDarkTheme(), content: @Composable () -> Unit) {
    MaterialTheme(colorScheme = if (dark) Dark else Light, typography = Typography, content = content)
}
