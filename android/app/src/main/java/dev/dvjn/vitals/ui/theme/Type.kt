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

/** Figures of one width, so counts line up and don't shift as they change. */
private const val TABULAR = "tnum"

/** Body text. */
val Body = TextStyle(fontFamily = Barlow, fontSize = 15.sp, lineHeight = 22.sp, fontFeatureSettings = TABULAR)

/** A row's name: body text with weight. */
val Strong = Body.copy(fontWeight = FontWeight.SemiBold)

/** Smaller body text: hints and details. */
val Meta = TextStyle(fontFamily = Barlow, fontSize = 13.sp, lineHeight = 18.sp, fontFeatureSettings = TABULAR)

/** Headings, buttons and numbers: condensed italic capitals. Upper-case the text where it's used. */
val Display = TextStyle(
    fontFamily = BarlowCondensed,
    fontWeight = FontWeight.ExtraBold,
    fontStyle = FontStyle.Italic,
    letterSpacing = 0.01.em,
    lineHeight = 1.05.em,
    fontFeatureSettings = TABULAR,
)

/** Labels and table heads: condensed spaced capitals. */
val Label = TextStyle(
    fontFamily = BarlowCondensed,
    fontWeight = FontWeight.Bold,
    fontSize = 14.sp,
    lineHeight = 18.sp,
    letterSpacing = 0.08.em,
)

val Typography = Typography(
    bodyLarge = Body,
    bodyMedium = Body,
    bodySmall = Meta,
    labelLarge = Label,
)
