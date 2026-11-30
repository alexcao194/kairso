package com.kairso.app.ui.theme

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.remember
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.sp

/** One semantic hue: text on soft background, the soft fill, its border, and the solid fill. */
@Immutable
data class Hue(val ink: Color, val soft: Color, val line: Color, val vivid: Color)

/** Status chip colors (bg / fg / dot), mirroring `--st-*` in web/app/globals.css. */
@Immutable
data class StatusColors(val bg: Color, val fg: Color, val dot: Color)

/**
 * Colors the screens use. Neutrals (surfaces, text, outlines, accent) come from the
 * Material 3 color scheme, so they follow Dynamic Color; the semantic hues (status,
 * priority, kinds) are Material "extended colors" for meaning that the scheme lacks.
 */
@Immutable
data class KColors(
    val bg: Color,
    val surface: Color,
    val surfaceSunken: Color,
    val border: Color,
    val borderStrong: Color,
    val ink: Color,
    val inkMuted: Color,
    val inkFaint: Color,
    val inkDisabled: Color,
    val accent: Color,
    val accentInk: Color,
    val accentSoft: Color,
    val danger: Color,
    val dangerBg: Color,
    val blue: Hue, val violet: Hue, val pink: Hue, val rose: Hue, val orange: Hue,
    val amber: Hue, val green: Hue, val teal: Hue, val cyan: Hue,
    val stBacklog: StatusColors, val stTodo: StatusColors, val stDoing: StatusColors,
    val stReview: StatusColors, val stDone: StatusColors, val stCancel: StatusColors,
    val chart1: Color, val chart2: Color,
    val isDark: Boolean,
) {
    val hues get() = listOf(blue, violet, pink, rose, orange, amber, green, teal, cyan)
}

private fun c(hex: Long) = Color(hex or 0xFF000000)

/** The semantic hues for light or dark, independent of the Material scheme. */
private data class Semantic(
    val blue: Hue, val violet: Hue, val pink: Hue, val rose: Hue, val orange: Hue, val amber: Hue, val green: Hue, val teal: Hue, val cyan: Hue,
    val stBacklog: StatusColors, val stTodo: StatusColors, val stDoing: StatusColors, val stReview: StatusColors, val stDone: StatusColors, val stCancel: StatusColors,
    val chart1: Color, val chart2: Color,
)

private val LightSemantic = Semantic(
    blue = Hue(c(0x1D4ED8), c(0xE4ECFF), c(0xB9CDFB), c(0x2563EB)),
    violet = Hue(c(0x6D28D9), c(0xEFE7FF), c(0xD3BFFA), c(0x7C3AED)),
    pink = Hue(c(0xBE185D), c(0xFFE6F1), c(0xF8BBD6), c(0xDB2777)),
    rose = Hue(c(0xBE123C), c(0xFFE5EA), c(0xF8B9C6), c(0xE11D48)),
    orange = Hue(c(0xB53A0A), c(0xFFEBD9), c(0xF8C99C), c(0xEA580C)),
    amber = Hue(c(0x92400E), c(0xFFF1C7), c(0xF2D47C), c(0xD97706)),
    green = Hue(c(0x047857), c(0xDAF6E8), c(0xA3E4C4), c(0x059669)),
    teal = Hue(c(0x0F766E), c(0xD8F5F1), c(0x9EE3DA), c(0x0D9488)),
    cyan = Hue(c(0x0E7490), c(0xD9F3FA), c(0x9ADAEA), c(0x0891B2)),
    stBacklog = StatusColors(c(0xE9ECF6), c(0x444A6B), c(0x8A91B0)),
    stTodo = StatusColors(c(0xE1EBFF), c(0x1D4ED8), c(0x3B82F6)),
    stDoing = StatusColors(c(0xFFEDC6), c(0x8A3F08), c(0xF59E0B)),
    stReview = StatusColors(c(0xEDE3FF), c(0x6427D4), c(0x8B5CF6)),
    stDone = StatusColors(c(0xD6F5E6), c(0x046C4E), c(0x10B981)),
    stCancel = StatusColors(c(0xFFE1E7), c(0xB21237), c(0xF43F5E)),
    chart1 = c(0x3B5BDB), chart2 = c(0x0F9463),
)

private val DarkSemantic = Semantic(
    blue = Hue(c(0x9DBBFF), c(0x1A2650), c(0x2E4390), c(0x3B6FF0)),
    violet = Hue(c(0xC4A8FF), c(0x271C4D), c(0x43308A), c(0x8B5CF6)),
    pink = Hue(c(0xFFA6CD), c(0x3A1830), c(0x6B2A57), c(0xEC4899)),
    rose = Hue(c(0xFFA3B5), c(0x3B1822), c(0x6E2A3D), c(0xF43F5E)),
    orange = Hue(c(0xFFB98A), c(0x3A2114), c(0x6C3D22), c(0xF97316)),
    amber = Hue(c(0xFFD37A), c(0x352713), c(0x66471B), c(0xF59E0B)),
    green = Hue(c(0x7EE2B0), c(0x12332A), c(0x1F6150), c(0x10B981)),
    teal = Hue(c(0x6FE0D3), c(0x102F30), c(0x1C5F60), c(0x14B8A6)),
    cyan = Hue(c(0x7DDBF2), c(0x0F2E3A), c(0x1B5B72), c(0x06B6D4)),
    stBacklog = StatusColors(c(0x24274B), c(0xB9BEE3), c(0x7E85B4)),
    stTodo = StatusColors(c(0x1A2650), c(0x9DBBFF), c(0x5B8CFF)),
    stDoing = StatusColors(c(0x33260F), c(0xFFD27A), c(0xF5A623)),
    stReview = StatusColors(c(0x2A1E52), c(0xC9B0FF), c(0x9B73FF)),
    stDone = StatusColors(c(0x10322A), c(0x7EE2B0), c(0x22C58B)),
    stCancel = StatusColors(c(0x3A1822), c(0xFF9FB2), c(0xFF5C7C)),
    chart1 = c(0x6E8BFF), chart2 = c(0x34C38F),
)

private fun kColors(scheme: ColorScheme, sem: Semantic, dark: Boolean) = KColors(
    bg = scheme.surface,
    surface = scheme.surface,
    surfaceSunken = scheme.surfaceContainer,
    border = scheme.outlineVariant,
    borderStrong = scheme.outline,
    ink = scheme.onSurface,
    inkMuted = scheme.onSurfaceVariant,
    inkFaint = scheme.onSurfaceVariant,
    inkDisabled = scheme.onSurface.copy(alpha = 0.38f),
    accent = scheme.primary,
    accentInk = scheme.primary,
    accentSoft = scheme.secondaryContainer,
    danger = scheme.error,
    dangerBg = scheme.errorContainer,
    blue = sem.blue, violet = sem.violet, pink = sem.pink, rose = sem.rose, orange = sem.orange,
    amber = sem.amber, green = sem.green, teal = sem.teal, cyan = sem.cyan,
    stBacklog = sem.stBacklog, stTodo = sem.stTodo, stDoing = sem.stDoing, stReview = sem.stReview, stDone = sem.stDone, stCancel = sem.stCancel,
    chart1 = sem.chart1, chart2 = sem.chart2,
    isDark = dark,
)

val LocalKColors = staticCompositionLocalOf { kColors(Brand.scheme(null, false), LightSemantic, false) }

/** Mono for task codes, dates, hours and counts (UI spec §1). */
val MonoFamily = FontFamily.Monospace

object K {
    val colors: KColors @Composable get() = LocalKColors.current
    val mono = TextStyle(fontFamily = MonoFamily, fontSize = 12.sp)
}

/** Brand color used inside a workspace that has none set (same default as the web). */
const val DEFAULT_BRAND = "#4F46E5"

/**
 * Material 3 theme with neutral black / white surfaces. [brandHex] null (sign-in,
 * workspace choice) keeps the accent black or white; inside a workspace it is the
 * workspace's brand color.
 */
@Composable
fun KairsoTheme(themeMode: String = "system", brandHex: String? = null, content: @Composable () -> Unit) {
    val dark = when (themeMode) {
        "dark" -> true
        "light" -> false
        else -> isSystemInDarkTheme()
    }
    val scheme = remember(brandHex, dark) { Brand.scheme(Brand.parse(brandHex), dark) }
    CompositionLocalProvider(LocalKColors provides kColors(scheme, if (dark) DarkSemantic else LightSemantic, dark)) {
        MaterialTheme(colorScheme = scheme, typography = KairsoTypography, shapes = KairsoShapes, content = content)
    }
}
