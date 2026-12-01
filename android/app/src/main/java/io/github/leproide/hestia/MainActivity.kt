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
package io.github.leproide.hestia

import android.content.Intent
import android.graphics.Color
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.res.stringResource
import kotlinx.coroutines.launch
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import io.github.leproide.hestia.data.ThemeMode
import io.github.leproide.hestia.ui.AppState
import io.github.leproide.hestia.ui.LocalAppState
import io.github.leproide.hestia.ui.PairLink
import io.github.leproide.hestia.ui.Screen
import io.github.leproide.hestia.ui.screens.ChangePasswordScreen
import io.github.leproide.hestia.ui.screens.ListDetailScreen
import io.github.leproide.hestia.ui.screens.ListEditorScreen
import io.github.leproide.hestia.ui.screens.ListsScreen
import io.github.leproide.hestia.ui.screens.LoadingScreen
import io.github.leproide.hestia.ui.screens.LoginScreen
import io.github.leproide.hestia.ui.screens.SettingsScreen
import io.github.leproide.hestia.ui.screens.UserEditorScreen
import io.github.leproide.hestia.ui.screens.UsersScreen
import io.github.leproide.hestia.ui.theme.HestiaTheme

class MainActivity : ComponentActivity() {
    private val state: AppState get() = (application as HestiaApp).state

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        PairLink.parse(intent?.dataString)?.let { state.pendingPair = it }
        enableEdgeToEdge()
        setContent {
            val dark = when (state.theme) {
                ThemeMode.SYSTEM -> isSystemInDarkTheme()
                ThemeMode.LIGHT -> false
                ThemeMode.DARK -> true
            }
            // Status/navigation bar icon colour must follow the app theme, not the system one.
            LaunchedEffect(dark) {
                val style = if (dark) SystemBarStyle.dark(Color.TRANSPARENT)
                else SystemBarStyle.light(Color.TRANSPARENT, Color.TRANSPARENT)
                enableEdgeToEdge(statusBarStyle = style, navigationBarStyle = style)
            }
            HestiaTheme(state.theme) {
                Surface(Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
                    CompositionLocalProvider(LocalAppState provides state) { Root(state) }
                }
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        PairLink.parse(intent.dataString)?.let { state.pendingPair = it }
    }

    override fun onStart() {
        super.onStart()
        state.foreground = true
    }

    override fun onStop() {
        state.foreground = false
        super.onStop()
    }
}

@Composable
private fun Root(state: AppState) {
    val snackbar = remember { SnackbarHostState() }
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    val updates = (ctx.applicationContext as HestiaApp).updates

    LaunchedEffect(Unit) { if (state.screen == Screen.Loading) state.start() }
    // Every time the app comes to the foreground (see UpdateState.check).
    LaunchedEffect(state.foreground) { if (state.foreground) updates.check(ctx, manual = false) }

    // The installer's confirmation dialog is started from the visible activity.
    val confirm = updates.pendingConfirm
    LaunchedEffect(confirm, state.foreground) {
        if (confirm != null && state.foreground) {
            updates.pendingConfirm = null
            try {
                ctx.startActivity(confirm)
            } catch (_: Exception) {
                updates.installFailed()
            }
        }
    }

    // Live updates while the app is visible and someone is signed in.
    val signedIn = state.me?.id
    LaunchedEffect(state.foreground, signedIn) {
        if (state.foreground && signedIn != null) state.syncLoop()
    }

    val msg = state.message
    LaunchedEffect(msg) {
        if (msg != null) {
            val text = if (msg.arg != null && msg.res == R.string.err_generic) ctx.getString(msg.res, msg.arg)
            else ctx.getString(msg.res)
            // Clear only after showing: clearing first would change the
            // effect key and cancel the snackbar immediately.
            snackbar.showSnackbar(text)
            state.message = null
        }
    }

    // System back: pop our stack; when it is empty, let the activity finish.
    BackHandler(enabled = state.screen != Screen.Lists && state.screen != Screen.Login) { state.back() }

    Box(Modifier.fillMaxSize()) {
        when (val s = state.screen) {
            Screen.Loading -> LoadingScreen()
            Screen.Login -> LoginScreen(state)
            is Screen.ChangePassword -> ChangePasswordScreen(state, s.forced)
            Screen.Lists -> ListsScreen(state)
            is Screen.ListDetail -> ListDetailScreen(state, s.id)
            is Screen.ListEditor -> ListEditorScreen(state, s.id)
            Screen.Users -> UsersScreen(state)
            is Screen.UserEditor -> UserEditorScreen(state, s.id)
            Screen.Settings -> SettingsScreen(state)
        }
        val rel = updates.available
        if (updates.showDialog && rel != null) {
            AlertDialog(
                onDismissRequest = { updates.later() },
                title = { Text(stringResource(R.string.update_available_title, rel.version)) },
                text = { Text(stringResource(R.string.update_available_text), style = MaterialTheme.typography.bodyMedium) },
                confirmButton = {
                    TextButton(onClick = { scope.launch { updates.install(ctx) } }) { Text(stringResource(R.string.update_install)) }
                },
                dismissButton = {
                    TextButton(onClick = { updates.later() }) { Text(stringResource(R.string.update_later)) }
                },
            )
        }
        SnackbarHost(
            snackbar,
            Modifier.align(Alignment.BottomCenter).navigationBarsPadding().padding(bottom = 88.dp),
        )
    }
}
