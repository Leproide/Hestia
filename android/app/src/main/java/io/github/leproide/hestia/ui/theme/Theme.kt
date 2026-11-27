/*
 * Hestia - shared lists for small groups
 * Copyright (C) 2026 Leproide
 * Author: https://github.com/Leproide
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
 * GNU General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program. If not, see <https://www.gnu.org/licenses/>.
 *
 * SPDX-License-Identifier: GPL-3.0-or-later
 */
package io.github.leproide.hestia.ui.theme

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Shapes
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.leproide.hestia.data.ThemeMode

// Palette from the mockup. Text colours were chosen for >= 4.5:1 contrast.
private val Light = lightColorScheme(
    primary = Color(0xFF3B5BDB),
    onPrimary = Color.White,
    primaryContainer = Color(0xFFE6ECFF),
    onPrimaryContainer = Color(0xFF2C46B0),
    secondary = Color(0xFF4A4F58),
    onSecondary = Color.White,
    // Selected chips and the navigation indicator use the secondary container:
    // without these Material falls back to its default lilac tones.
    secondaryContainer = Color(0xFFD5DEFF),
    onSecondaryContainer = Color(0xFF14247A),
    tertiary = Color(0xFF0F766E),
    onTertiary = Color.White,
    surfaceTint = Color.Transparent,
    background = Color(0xFFF5F5F2),
    onBackground = Color(0xFF16181D),
    surface = Color(0xFFF5F5F2),
    onSurface = Color(0xFF16181D),
    surfaceVariant = Color(0xFFECEDE8),
    onSurfaceVariant = Color(0xFF555A64),
    surfaceContainerLowest = Color.White,
    surfaceContainerLow = Color.White,
    surfaceContainer = Color.White,
    surfaceContainerHigh = Color(0xFFF0F0EC),
    surfaceContainerHighest = Color(0xFFE8E9E4),
    outline = Color(0xFFBFC1BA),
    outlineVariant = Color(0xFFE3E4DF),
    error = Color(0xFFB42318),
    onError = Color.White,
)

private val Dark = darkColorScheme(
    primary = Color(0xFF9DB0FF),
    onPrimary = Color(0xFF0E1A4F),
    primaryContainer = Color(0xFF2A3A80),
    onPrimaryContainer = Color(0xFFDCE3FF),
    secondary = Color(0xFFB9BDC6),
    onSecondary = Color(0xFF1B1D22),
    secondaryContainer = Color(0xFF34479E),
    onSecondaryContainer = Color(0xFFE3E8FF),
    tertiary = Color(0xFF5EEAD4),
    onTertiary = Color(0xFF042F2B),
    surfaceTint = Color.Transparent,
    background = Color(0xFF121317),
    onBackground = Color(0xFFECEDEF),
    surface = Color(0xFF121317),
    onSurface = Color(0xFFECEDEF),
    surfaceVariant = Color(0xFF24262C),
    onSurfaceVariant = Color(0xFFA9ADB6),
    surfaceContainerLowest = Color(0xFF16181C),
    surfaceContainerLow = Color(0xFF1B1D22),
    surfaceContainer = Color(0xFF1B1D22),
    surfaceContainerHigh = Color(0xFF24262C),
    surfaceContainerHighest = Color(0xFF2C2F36),
    outline = Color(0xFF5A5E67),
    outlineVariant = Color(0xFF30333A),
    error = Color(0xFFFF8A80),
    onError = Color(0xFF3B0A06),
)

/** Extra colours not covered by Material roles. */
@Immutable
data class HestiaColors(
    val noteBg: Color,
    val noteBorder: Color,
    val noteText: Color,
    val noteMeta: Color,
    val dark: Boolean,
)

val LocalHestiaColors = staticCompositionLocalOf {
    HestiaColors(Color(0xFFFFF6DB), Color(0xFFF1DF9E), Color(0xFF3D2E00), Color(0xFF6B5300), false)
}

/**
 * Saturated colours for list badges and swatches (same in light and dark
 * theme). White bold initials on them stay readable (large-text contrast).
 */
fun listColor(key: String): Color = Color(
    when (key) {
        "orange" -> 0xFFE8590C
        "yellow" -> 0xFFE67700
        "green" -> 0xFF2F9E44
        "purple" -> 0xFF7048E8
        "red" -> 0xFFE03131
        "teal" -> 0xFF0C8599
        "gray" -> 0xFF495057
        else -> 0xFF3B5BDB
    }
)

/** User avatar palette (keys chosen on the server). White text >= 4.5:1. */
val USER_COLOR_VALUES: Map<String, Long> = linkedMapOf(
    "blue" to 0xFF3B5BDB,
    "orange" to 0xFFC2410C,
    "green" to 0xFF2F7D4F,
    "purple" to 0xFF7C3AED,
    "red" to 0xFFB42318,
    "teal" to 0xFF0F766E,
    "pink" to 0xFFBE185D,
    "brown" to 0xFF8A4B08,
    "slate" to 0xFF475569,
    "amber" to 0xFFB45309,
)

/** Colour for a user: their chosen key, or a stable fallback from the id. */
fun userColor(key: String?, id: String): Color {
    key?.let { USER_COLOR_VALUES[it] }?.let { return Color(it) }
    val values = USER_COLOR_VALUES.values.toList()
    return Color(values[(id.hashCode() and 0x7fffffff) % values.size])
}

private val AppTypography = Typography().let { t ->
    t.copy(
        headlineMedium = t.headlineMedium.copy(fontWeight = FontWeight.Bold, fontSize = 28.sp),
        titleLarge = t.titleLarge.copy(fontWeight = FontWeight.Bold, fontSize = 20.sp),
        titleMedium = t.titleMedium.copy(fontWeight = FontWeight.SemiBold, fontSize = 16.sp),
        labelLarge = TextStyle(fontWeight = FontWeight.SemiBold, fontSize = 15.sp),
    )
}

private val AppShapes = Shapes(
    small = RoundedCornerShape(10.dp),
    medium = RoundedCornerShape(14.dp),
    large = RoundedCornerShape(18.dp),
)

@Composable
fun HestiaTheme(mode: ThemeMode, content: @Composable () -> Unit) {
    val dark = when (mode) {
        ThemeMode.SYSTEM -> isSystemInDarkTheme()
        ThemeMode.LIGHT -> false
        ThemeMode.DARK -> true
    }
    val extra = if (dark) {
        HestiaColors(Color(0xFF2E2710), Color(0xFF5A4A1A), Color(0xFFF5E6B8), Color(0xFFD9C27A), true)
    } else {
        HestiaColors(Color(0xFFFFF6DB), Color(0xFFF1DF9E), Color(0xFF3D2E00), Color(0xFF6B5300), false)
    }
    CompositionLocalProvider(LocalHestiaColors provides extra) {
        MaterialTheme(
            colorScheme = if (dark) Dark else Light,
            typography = AppTypography,
            shapes = AppShapes,
            content = content,
        )
    }
}
