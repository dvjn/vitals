package dev.dvjn.vitals.ui.theme

import androidx.compose.material3.Typography
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.em
import androidx.compose.ui.unit.sp
import dev.dvjn.vitals.R

private val Barlow = FontFamily(Font(R.font.barlow_regular, FontWeight.Normal))

private val BarlowCondensed = FontFamily(
    Font(R.font.barlow_condensed_bold, FontWeight.Bold),
    Font(R.font.barlow_condensed_bold_italic, FontWeight.Bold, FontStyle.Italic),
    Font(R.font.barlow_condensed_extrabold_italic, FontWeight.ExtraBold, FontStyle.Italic),
)

// Digits of one width, so a number that changes doesn't move the text after it.
private const val TABULAR = "tnum"

private fun TextStyle.body() = copy(fontFamily = Barlow, letterSpacing = 0.sp, fontFeatureSettings = TABULAR)

private fun TextStyle.display() = copy(
    fontFamily = BarlowCondensed,
    fontWeight = FontWeight.ExtraBold,
    fontStyle = FontStyle.Italic,
    letterSpacing = 0.01.em,
    fontFeatureSettings = TABULAR,
)

private fun TextStyle.label() = copy(
    fontFamily = BarlowCondensed,
    fontWeight = FontWeight.Bold,
    letterSpacing = 0.03.em,
    fontFeatureSettings = TABULAR,
)

/** The web app's faces: Barlow Condensed for titles, buttons and labels, a size up as it's narrow; Barlow for the rest. */
internal val VitalsTypography = Typography().run {
    Typography(
        displayLarge = displayLarge.display(),
        displayMedium = displayMedium.display(),
        displaySmall = displaySmall.display(),
        headlineLarge = headlineLarge.display(),
        headlineMedium = headlineMedium.display(),
        headlineSmall = headlineSmall.display().copy(fontSize = 28.sp),
        titleLarge = titleLarge.display().copy(fontSize = 28.sp, lineHeight = 32.sp),
        titleMedium = titleMedium.display().copy(fontSize = 20.sp),
        titleSmall = titleSmall.display().copy(fontSize = 18.sp),
        bodyLarge = bodyLarge.body(),
        bodyMedium = bodyMedium.body(),
        bodySmall = bodySmall.body(),
        labelLarge = labelLarge.label().copy(fontSize = 17.sp, fontStyle = FontStyle.Italic),
        labelMedium = labelMedium.label().copy(fontSize = 14.sp),
        labelSmall = labelSmall.label().copy(fontSize = 13.sp),
    )
}
