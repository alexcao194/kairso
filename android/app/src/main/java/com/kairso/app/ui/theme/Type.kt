package com.kairso.app.ui.theme

import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Shapes
import androidx.compose.material3.Typography
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.em
import androidx.compose.ui.unit.sp
import com.kairso.app.R

/** Be Vietnam Pro, the web app's typeface (OFL), bundled so text looks the same everywhere. */
val KairsoFamily = FontFamily(
    Font(R.font.be_vietnam_pro_regular, FontWeight.Normal),
    Font(R.font.be_vietnam_pro_medium, FontWeight.Medium),
    Font(R.font.be_vietnam_pro_semibold, FontWeight.SemiBold),
    Font(R.font.be_vietnam_pro_bold, FontWeight.Bold),
)

private fun style(size: Int, line: Int, weight: FontWeight, tracking: Double = 0.0) = TextStyle(
    fontFamily = KairsoFamily, fontWeight = weight, fontSize = size.sp, lineHeight = line.sp, letterSpacing = tracking.em,
)

/**
 * Material 3 type scale in Be Vietnam Pro, with tighter tracking than the Roboto
 * defaults (the wide 0.5sp body tracking is what makes stock Material look dated).
 */
val KairsoTypography = Typography(
    displayLarge = style(52, 60, FontWeight.Bold, -0.03),
    displayMedium = style(42, 50, FontWeight.Bold, -0.03),
    displaySmall = style(34, 42, FontWeight.Bold, -0.025),
    headlineLarge = style(30, 38, FontWeight.Bold, -0.02),
    headlineMedium = style(26, 34, FontWeight.Bold, -0.02),
    headlineSmall = style(22, 30, FontWeight.SemiBold, -0.015),
    titleLarge = style(20, 28, FontWeight.SemiBold, -0.01),
    titleMedium = style(16, 24, FontWeight.SemiBold, -0.005),
    titleSmall = style(14, 20, FontWeight.SemiBold),
    bodyLarge = style(16, 24, FontWeight.Normal),
    bodyMedium = style(14, 20, FontWeight.Normal),
    bodySmall = style(12, 16, FontWeight.Normal, 0.005),
    labelLarge = style(14, 20, FontWeight.Medium),
    labelMedium = style(12, 16, FontWeight.Medium, 0.005),
    labelSmall = style(11, 16, FontWeight.Medium, 0.01),
)

/** Rounder corners than the Material defaults: cards 20dp, sheets/dialogs 28dp. */
val KairsoShapes = Shapes(
    extraSmall = RoundedCornerShape(8.dp),
    small = RoundedCornerShape(12.dp),
    medium = RoundedCornerShape(20.dp),
    large = RoundedCornerShape(24.dp),
    extraLarge = RoundedCornerShape(28.dp),
)
