package com.kairso.app.ui.theme

import androidx.compose.material3.ColorScheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import kotlin.math.abs
import kotlin.math.max
import kotlin.math.min

/**
 * Color schemes for Kairso: neutral black / white / gray surfaces, plus one accent.
 * Outside a workspace the accent is black (light) or white (dark); inside, it is the
 * workspace's brand color, with lightness adjusted for WCAG AA contrast the way
 * web/lib/domain/brand.ts does.
 */
object Brand {
    private val hex = Regex("^#?[0-9A-Fa-f]{6}$")

    fun parse(value: String?): Color? {
        if (value == null || !hex.matches(value)) return null
        return Color(0xFF000000 or value.removePrefix("#").toLong(16))
    }

    private fun contrast(a: Color, b: Color): Float {
        val la = a.luminance(); val lb = b.luminance()
        return (max(la, lb) + 0.05f) / (min(la, lb) + 0.05f)
    }

    private fun toHsl(c: Color): FloatArray {
        val r = c.red; val g = c.green; val b = c.blue
        val mx = maxOf(r, g, b); val mn = minOf(r, g, b); val d = mx - mn
        val l = (mx + mn) / 2
        if (d == 0f) return floatArrayOf(0f, 0f, l)
        val s = d / (1 - abs(2 * l - 1))
        var h = when (mx) {
            r -> ((g - b) / d) % 6
            g -> (b - r) / d + 2
            else -> (r - g) / d + 4
        } * 60
        if (h < 0) h += 360
        return floatArrayOf(h, s, l)
    }

    private fun fromHsl(h: Float, s: Float, l: Float): Color {
        val c = (1 - abs(2 * l - 1)) * s
        val x = c * (1 - abs((h / 60) % 2 - 1))
        val m = l - c / 2
        val (r, g, b) = when {
            h < 60 -> Triple(c, x, 0f); h < 120 -> Triple(x, c, 0f); h < 180 -> Triple(0f, c, x)
            h < 240 -> Triple(0f, x, c); h < 300 -> Triple(x, 0f, c); else -> Triple(c, 0f, x)
        }
        return Color((r + m).coerceIn(0f, 1f), (g + m).coerceIn(0f, 1f), (b + m).coerceIn(0f, 1f))
    }

    /** Shift lightness away from [bg] until [c] reaches [minContrast] against it. */
    private fun ensure(c: Color, bg: Color, minContrast: Float): Color {
        val (h, s, l0) = toHsl(c)
        val darker = bg.luminance() > 0.4f
        var l = l0
        var cur = c
        repeat(100) {
            if (contrast(cur, bg) >= minContrast) return cur
            l = (l + if (darker) -0.01f else 0.01f).coerceIn(0f, 1f)
            cur = fromHsl(h, s, l)
        }
        return cur
    }

    private fun mix(a: Color, b: Color, t: Float) = Color(a.red + (b.red - a.red) * t, a.green + (b.green - a.green) * t, a.blue + (b.blue - a.blue) * t)

    private val White = Color(0xFFFFFFFF)
    private val NearBlack = Color(0xFF111111)
    private fun onColor(bg: Color) = if (contrast(bg, White) >= contrast(bg, NearBlack)) White else NearBlack

    // Neutral surfaces (no hue). The page is a soft gray and cards/sheets are white
    // (dark: black page, raised gray cards), like current Google and Apple apps.
    private val L = object {
        val surface = Color(0xFFF4F4F6); val bg = Color(0xFFF4F4F6); val onSurface = Color(0xFF111113); val onVariant = Color(0xFF6B6B73)
        val c0 = Color(0xFFFFFFFF); val c1 = Color(0xFFFFFFFF); val c2 = Color(0xFFECECF0); val c3 = Color(0xFFE6E6EB); val c4 = Color(0xFFDFDFE5)
        val outline = Color(0xFF8A8A93); val outlineVariant = Color(0xFFE2E2E8)
    }
    private val D = object {
        val surface = Color(0xFF000000); val bg = Color(0xFF000000); val onSurface = Color(0xFFF4F4F6); val onVariant = Color(0xFFA1A1AA)
        val c0 = Color(0xFF000000); val c1 = Color(0xFF1A1A1D); val c2 = Color(0xFF202024); val c3 = Color(0xFF2A2A2F); val c4 = Color(0xFF34343A)
        val outline = Color(0xFF8C8C95); val outlineVariant = Color(0xFF2E2E33)
    }

    /** Material scheme: [brand] null gives the monochrome scheme used outside a workspace. */
    fun scheme(brand: Color?, dark: Boolean): ColorScheme {
        if (!dark) {
            val primary = brand?.let { ensure(it, L.surface, 4.5f) } ?: NearBlack
            val container = brand?.let { mix(L.c1, it, 0.12f) } ?: Color(0xFFE6E6EB)
            val onContainer = brand?.let { ensure(it, container, 4.5f) } ?: NearBlack
            return lightColorScheme(
                primary = primary, onPrimary = onColor(primary), primaryContainer = container, onPrimaryContainer = onContainer,
                secondary = primary, onSecondary = onColor(primary), secondaryContainer = container, onSecondaryContainer = onContainer,
                tertiary = primary, onTertiary = onColor(primary), tertiaryContainer = container, onTertiaryContainer = onContainer,
                background = L.bg, onBackground = L.onSurface, surface = L.surface, onSurface = L.onSurface,
                surfaceVariant = L.c3, onSurfaceVariant = L.onVariant, outline = L.outline, outlineVariant = L.outlineVariant,
                surfaceContainerLowest = L.c0, surfaceContainerLow = L.c1, surfaceContainer = L.c2, surfaceContainerHigh = L.c3, surfaceContainerHighest = L.c4,
                surfaceTint = primary, inverseSurface = Color(0xFF1C1C1F), inverseOnSurface = Color(0xFFF2F2F2), inversePrimary = brand ?: White,
            )
        }
        val primary = brand?.let { ensure(it, D.surface, 4.5f) } ?: Color(0xFFF2F2F2)
        val container = brand?.let { mix(D.c1, it, 0.30f) } ?: Color(0xFF2E2E33)
        val onContainer = brand?.let { ensure(it, container, 4.5f) } ?: Color(0xFFF2F2F2)
        return darkColorScheme(
            primary = primary, onPrimary = onColor(primary), primaryContainer = container, onPrimaryContainer = onContainer,
            secondary = primary, onSecondary = onColor(primary), secondaryContainer = container, onSecondaryContainer = onContainer,
            tertiary = primary, onTertiary = onColor(primary), tertiaryContainer = container, onTertiaryContainer = onContainer,
            background = D.bg, onBackground = D.onSurface, surface = D.surface, onSurface = D.onSurface,
            surfaceVariant = D.c3, onSurfaceVariant = D.onVariant, outline = D.outline, outlineVariant = D.outlineVariant,
            surfaceContainerLowest = D.c0, surfaceContainerLow = D.c1, surfaceContainer = D.c2, surfaceContainerHigh = D.c3, surfaceContainerHighest = D.c4,
            surfaceTint = primary, inverseSurface = Color(0xFFE6E6E6), inverseOnSurface = Color(0xFF1E1E1E), inversePrimary = brand ?: NearBlack,
        )
    }
}
