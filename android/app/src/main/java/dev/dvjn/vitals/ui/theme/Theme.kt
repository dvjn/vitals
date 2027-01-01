package dev.dvjn.vitals.ui.theme

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Shapes
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp

private val Ink = Color(0xFF0A0B0D)
private val Volt = Color(0xFFC6F000)
private val VoltBright = Color(0xFFD4FF3A)
private val VoltText = Color(0xFF4A6400)

/** The web app's colours as Material roles; volt can't be read on the pale background, so there `primary` is its dark green. */
internal val Light = lightColorScheme(
    primary = VoltText,
    onPrimary = Color.White,
    primaryContainer = Volt,
    onPrimaryContainer = Ink,
    inversePrimary = VoltBright,
    secondary = VoltText,
    onSecondary = Color.White,
    // Deeper than the web's soft accent, which a tonal button on this background would be lost in.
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
    onSurfaceVariant = Color(0xFF5D636B),
    surfaceTint = Ink,
    inverseSurface = Color(0xFF15171B),
    inverseOnSurface = Color(0xFFF5F6F7),
    error = Color(0xFFD0102F),
    onError = Color.White,
    errorContainer = Color(0xFFFBDDE2),
    onErrorContainer = Color(0xFF5C0010),
    outline = Color(0xFF7A8088),
    outlineVariant = Color(0xFFC4C8C0),
    scrim = Color.Black,
    surfaceBright = Color(0xFFFFFFFF),
    surfaceDim = Color(0xFFD9DCD6),
    surfaceContainerLowest = Color(0xFFFFFFFF),
    surfaceContainerLow = Color(0xFFFFFFFF),
    surfaceContainer = Color(0xFFE4E7E1),
    surfaceContainerHigh = Color(0xFFFFFFFF),
    surfaceContainerHighest = Color(0xFFE4E7E1),
)

internal val Dark = darkColorScheme(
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
    onSurfaceVariant = Color(0xFF8A909A),
    surfaceTint = Color(0xFFF5F6F7),
    inverseSurface = Color(0xFFF5F6F7),
    inverseOnSurface = Ink,
    error = Color(0xFFFF4D6A),
    onError = Ink,
    errorContainer = Color(0xFF3D1219),
    onErrorContainer = Color(0xFFFFC2CC),
    outline = Color(0xFF6B717A),
    outlineVariant = Color(0xFF353943),
    scrim = Color.Black,
    surfaceBright = Color(0xFF262930),
    surfaceDim = Ink,
    surfaceContainerLowest = Ink,
    surfaceContainerLow = Color(0xFF15171B),
    surfaceContainer = Color(0xFF22252B),
    surfaceContainerHigh = Color(0xFF15171B),
    surfaceContainerHighest = Color(0xFF22252B),
)

private val Square = RoundedCornerShape(0.dp)

private val SquareShapes = Shapes(
    extraSmall = Square,
    small = Square,
    medium = Square,
    large = Square,
    extraLarge = Square,
    largeIncreased = Square,
    extraLargeIncreased = Square,
    extraExtraLarge = Square,
)

@Composable
fun VitalsTheme(dark: Boolean = isSystemInDarkTheme(), content: @Composable () -> Unit) {
    MaterialTheme(
        colorScheme = if (dark) Dark else Light,
        shapes = SquareShapes,
        typography = VitalsTypography,
        content = content,
    )
}
