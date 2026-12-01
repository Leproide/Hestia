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
@file:OptIn(ExperimentalMaterial3Api::class)

package io.github.leproide.hestia.ui.screens

import android.app.LocaleManager
import android.content.Context
import android.os.Build
import android.os.LocaleList
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import io.github.leproide.hestia.HestiaApp
import io.github.leproide.hestia.R
import io.github.leproide.hestia.data.ThemeMode
import io.github.leproide.hestia.ui.AppState
import io.github.leproide.hestia.ui.ChipLabel
import io.github.leproide.hestia.ui.ChipRow
import io.github.leproide.hestia.ui.ColorPicker
import io.github.leproide.hestia.ui.PhotoEditor
import io.github.leproide.hestia.ui.colorLabelRes
import io.github.leproide.hestia.ui.theme.USER_COLOR_VALUES
import androidx.compose.ui.graphics.Color
import io.github.leproide.hestia.ui.Screen
import kotlinx.coroutines.launch

/** Current per-app language tag ("" = follow system). API 33+ only. */
private fun currentLang(ctx: Context): String =
    if (Build.VERSION.SDK_INT >= 33) {
        ctx.getSystemService(LocaleManager::class.java)?.applicationLocales?.toLanguageTags() ?: ""
    } else ""

private fun setLang(ctx: Context, tag: String) {
    if (Build.VERSION.SDK_INT >= 33) {
        // The system recreates the activity with the new locale.
        ctx.getSystemService(LocaleManager::class.java)?.applicationLocales =
            if (tag.isEmpty()) LocaleList.getEmptyLocaleList() else LocaleList.forLanguageTags(tag)
    }
}

@Composable
fun SettingsScreen(state: AppState) {
    val scope = rememberCoroutineScope()
    val ctx = LocalContext.current
    val me = state.me
    var lang by remember { mutableStateOf(currentLang(ctx)) }

    Scaffold(
        topBar = {
            TopAppBar(title = { Text(stringResource(R.string.settings), style = MaterialTheme.typography.headlineMedium) })
        },
        bottomBar = { MainNavBar(state, Screen.Settings) },
    ) { pad ->
        Column(
            Modifier.padding(pad).verticalScroll(rememberScrollState()).padding(20.dp),
            verticalArrangement = Arrangement.spacedBy(24.dp),
        ) {
            Section(stringResource(R.string.account)) {
                if (me != null) {
                    Column {
                        Text(me.displayName, style = MaterialTheme.typography.titleMedium)
                        Text(stringResource(R.string.signed_in_as, "@" + me.username),
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
                Text(stringResource(R.string.server) + ": " + state.serverUrl,
                    style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                OutlinedButton(
                    onClick = { state.navigate(Screen.ChangePassword(forced = false)) },
                    modifier = Modifier.fillMaxWidth(),
                ) { Text(stringResource(R.string.change_password), maxLines = 1) }
                OutlinedButton(
                    onClick = { scope.launch { state.logout() } },
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Icon(painterResource(R.drawable.ic_logout), null, Modifier.padding(end = 6.dp))
                    Text(stringResource(R.string.sign_out), maxLines = 1)
                }
            }

            if (me != null) {
                Section(stringResource(R.string.profile)) {
                    PhotoEditor(
                        user = me.toPublic(),
                        enabled = !state.busy,
                        onCropped = { jpeg -> scope.launch { state.changeAvatar(null, jpeg) } },
                        onRemove = { scope.launch { state.changeAvatar(null, null) } },
                    )
                    Text(stringResource(R.string.photo_hint), style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Text(stringResource(R.string.avatar_color), style = MaterialTheme.typography.titleSmall)
                    ColorPicker(
                        keys = USER_COLOR_VALUES.keys.toList(),
                        selected = me.color,
                        colorOf = { Color(USER_COLOR_VALUES.getValue(it)) },
                        labelOf = { stringResource(colorLabelRes(it)) },
                        onSelect = { c -> scope.launch { state.changeMyColor(c) } },
                        enabled = !state.busy,
                        circle = true,
                    )
                }
            }

            Section(stringResource(R.string.theme)) {
                ChipRow {
                    ThemeMode.entries.forEach { t ->
                        val label = when (t) {
                            ThemeMode.SYSTEM -> R.string.theme_system
                            ThemeMode.LIGHT -> R.string.theme_light
                            ThemeMode.DARK -> R.string.theme_dark
                        }
                        FilterChip(state.theme == t, { state.changeTheme(t) }, { ChipLabel(stringResource(label)) })
                    }
                }
            }

            Section(stringResource(R.string.language)) {
                if (Build.VERSION.SDK_INT >= 33) {
                    ChipRow {
                        listOf("" to R.string.lang_system, "en" to R.string.lang_en, "it" to R.string.lang_it)
                            .forEach { (tag, label) ->
                                FilterChip(lang == tag, { lang = tag; setLang(ctx, tag) }, { ChipLabel(stringResource(label)) })
                            }
                    }
                } else {
                    Text(stringResource(R.string.language_hint_old), style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
            val updates = (ctx.applicationContext as HestiaApp).updates
            Section(stringResource(R.string.app_updates)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f).padding(end = 12.dp)) {
                        Text(stringResource(R.string.update_check_auto), style = MaterialTheme.typography.bodyLarge)
                        Text(stringResource(R.string.update_check_hint), style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    Switch(checked = updates.enabled, onCheckedChange = { updates.changeEnabled(it) })
                }
                Text(stringResource(R.string.update_version, updates.currentVersion(ctx)),
                    style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                val rel = updates.available
                if (rel != null) {
                    OutlinedButton(
                        onClick = { updates.openDialog() },
                        enabled = !updates.installing,
                        modifier = Modifier.fillMaxWidth(),
                    ) { Text(stringResource(R.string.update_available_title, rel.version), maxLines = 1) }
                } else {
                    OutlinedButton(
                        onClick = { scope.launch { updates.check(ctx, manual = true) } },
                        enabled = !updates.checking && !updates.installing,
                        modifier = Modifier.fillMaxWidth(),
                    ) { Text(stringResource(R.string.update_check_now), maxLines = 1) }
                }
            }
            Spacer(Modifier.height(8.dp))
        }
    }
}

@Composable
private fun Section(title: String, content: @Composable () -> Unit) {
    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Text(title, style = MaterialTheme.typography.titleSmall, color = MaterialTheme.colorScheme.primary)
        Surface(
            color = MaterialTheme.colorScheme.surfaceContainer,
            shape = RoundedCornerShape(18.dp),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(14.dp)) { content() }
        }
    }
}
