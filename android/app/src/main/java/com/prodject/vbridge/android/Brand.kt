package com.prodject.vbridge.android

import androidx.compose.material3.ColorScheme
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.em

// Фирменный стиль Dypster «Искра»: лайм на графите.
internal val Lime = Color(0xFFC8FF3D)
internal val Graphite = Color(0xFF111210)

internal val Unbounded = FontFamily(Font(R.font.unbounded_bold, FontWeight.Bold))
internal val Montserrat = FontFamily(
    Font(R.font.montserrat_regular, FontWeight.Normal),
    Font(R.font.montserrat_medium, FontWeight.Medium),
    Font(R.font.montserrat_semibold, FontWeight.SemiBold),
    Font(R.font.montserrat_semibold, FontWeight.Bold),
)

// В светлой теме лайм на белом не читается, поэтому акцент для текста — тёмно-оливковый,
// а лайм остаётся только заливкой (кнопка), на которой всегда графитовый текст.
internal fun dypsterColors(dark: Boolean): ColorScheme = if (dark) darkColorScheme(
    primary = Lime, onPrimary = Graphite,
    background = Graphite, onBackground = Color(0xFFF2F2EA),
    surface = Color(0xFF1C1D1A), onSurface = Color(0xFFF2F2EA),
    surfaceContainer = Color(0xFF26281F), surfaceVariant = Color(0xFF26281F),
    onSurfaceVariant = Color(0xFFA3A59A), outline = Color(0xFF3A3C33), outlineVariant = Color(0xFF2A2C25),
    secondaryContainer = Color(0xFF2E3322), onSecondaryContainer = Lime,
    errorContainer = Color(0xFF3A2320), onErrorContainer = Color(0xFFFFD9D2),
) else lightColorScheme(
    primary = Color(0xFF3D5600), onPrimary = Color.White,
    background = Color(0xFFF6F7F1), onBackground = Color(0xFF151612),
    surface = Color.White, onSurface = Color(0xFF151612),
    surfaceContainer = Color(0xFFEDEFE4), surfaceVariant = Color(0xFFE7E9DE),
    onSurfaceVariant = Color(0xFF5D6052), outline = Color(0xFFC9CCBD), outlineVariant = Color(0xFFDDE0D2),
    secondaryContainer = Color(0xFFE3EBC8), onSecondaryContainer = Color(0xFF2A3B00),
    errorContainer = Color(0xFFFFE3DD), onErrorContainer = Color(0xFF5C1A10),
)

internal fun dypsterTypography(): Typography {
    val b = Typography()
    // Высота строки — относительно размера шрифта (em), иначе мелкий текст получает огромные интервалы
    fun TextStyle.body() = copy(fontFamily = Montserrat, lineHeight = 1.3.em)
    fun TextStyle.head() = copy(fontFamily = Unbounded, lineHeight = 1.2.em)
    return Typography(
        displayLarge = b.displayLarge.head(), displayMedium = b.displayMedium.head(), displaySmall = b.displaySmall.head(),
        headlineLarge = b.headlineLarge.head(), headlineMedium = b.headlineMedium.head(), headlineSmall = b.headlineSmall.head(),
        titleLarge = b.titleLarge.body(), titleMedium = b.titleMedium.body(), titleSmall = b.titleSmall.body(),
        bodyLarge = b.bodyLarge.body(), bodyMedium = b.bodyMedium.body(), bodySmall = b.bodySmall.body(),
        labelLarge = b.labelLarge.body(), labelMedium = b.labelMedium.body(), labelSmall = b.labelSmall.body(),
    )
}
