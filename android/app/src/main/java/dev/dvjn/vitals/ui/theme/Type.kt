package dev.dvjn.vitals.ui.theme

import androidx.compose.material3.Typography
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import dev.dvjn.vitals.R

val Barlow = FontFamily(
    Font(R.font.barlow_regular, FontWeight.Normal),
    Font(R.font.barlow_medium, FontWeight.Medium),
    Font(R.font.barlow_semibold, FontWeight.SemiBold),
    Font(R.font.barlow_bold, FontWeight.Bold),
)

val BarlowCondensed = FontFamily(
    Font(R.font.barlow_condensed_bold, FontWeight.Bold),
    Font(R.font.barlow_condensed_bold_italic, FontWeight.Bold, FontStyle.Italic),
    Font(R.font.barlow_condensed_extrabold_italic, FontWeight.ExtraBold, FontStyle.Italic),
)

private val base = Typography()

/**
 * The app bar's title and the status card's headline: Barlow Condensed bold
 * italic, at Material's sizes. The large app bar sets its title in
 * headlineMedium, and titleLarge once collapsed.
 */
private fun TextStyle.display() = copy(fontFamily = BarlowCondensed, fontWeight = FontWeight.Bold, fontStyle = FontStyle.Italic)

/** Body and label text: Barlow, with figures of one width so counts don't shift as they change. */
private fun TextStyle.text(weight: FontWeight = FontWeight.Normal) =
    copy(fontFamily = Barlow, fontWeight = weight, fontFeatureSettings = "tnum")

/** Material 3's type scale in the web app's faces: Barlow for everything else, dialog titles included. */
val Typography = Typography(
    displayLarge = base.displayLarge.display(),
    displayMedium = base.displayMedium.display(),
    displaySmall = base.displaySmall.display(),
    headlineLarge = base.headlineLarge.display(),
    headlineMedium = base.headlineMedium.display(),
    headlineSmall = base.headlineSmall.text(FontWeight.SemiBold),
    titleLarge = base.titleLarge.display(),
    titleMedium = base.titleMedium.text(FontWeight.SemiBold),
    titleSmall = base.titleSmall.text(FontWeight.SemiBold),
    bodyLarge = base.bodyLarge.text(),
    bodyMedium = base.bodyMedium.text(),
    bodySmall = base.bodySmall.text(),
    labelLarge = base.labelLarge.text(FontWeight.SemiBold),
    labelMedium = base.labelMedium.text(FontWeight.Medium),
    labelSmall = base.labelSmall.text(FontWeight.Medium),
)
