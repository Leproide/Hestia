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
package io.github.leproide.hestia.ui

import android.content.Context
import android.content.Intent
import android.content.pm.ApplicationInfo
import android.net.Uri
import android.provider.Settings
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import io.github.leproide.hestia.R
import io.github.leproide.hestia.data.AppUpdater
import io.github.leproide.hestia.data.Prefs
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.File
import java.time.LocalDate
import java.time.ZoneId

/**
 * In-app update state: check every time the app comes to the foreground (if
 * enabled), dialog, download, install. "Not now" silences the automatic
 * reminder until the next day.
 *
 * The app follows its server: an update is offered when the paired server
 * runs a newer version than the app, and the APK of that same version is
 * downloaded from the project's GitHub release. Servers older than 2.0.8
 * (no /api/version) and unpaired apps fall back to GitHub's latest release.
 */
class UpdateState(private val prefs: Prefs, private val app: AppState) {
    var enabled by mutableStateOf(prefs.updateCheck)
        private set
    var available by mutableStateOf<AppUpdater.Release?>(null)
        private set
    var showDialog by mutableStateOf(false)
        private set
    var checking by mutableStateOf(false)
        private set
    var installing by mutableStateOf(false)
        private set

    /** System confirmation dialog to start from the visible activity. */
    var pendingConfirm by mutableStateOf<Intent?>(null)

    fun changeEnabled(v: Boolean) {
        prefs.updateCheck = v
        enabled = v
        if (!v) {
            available = null
            showDialog = false
        }
    }

    fun currentVersion(ctx: Context): String = try {
        ctx.packageManager.getPackageInfo(ctx.packageName, 0).versionName ?: ""
    } catch (_: Exception) {
        ""
    }

    // Debug builds are signed with another key: Android would refuse the update.
    private fun isDebug(ctx: Context) = (ctx.applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE) != 0

    /**
     * Automatic check each time the app is opened, unless snoozed with "Not
     * now" (until tomorrow). Openings within a minute reuse the last answer
     * (returning from the system install dialog, for example). [manual]
     * skips both.
     */
    suspend fun check(ctx: Context, manual: Boolean) {
        if (checking || installing) return
        val now = System.currentTimeMillis()
        if (!manual) {
            if (!enabled || isDebug(ctx) || now < prefs.updateSnoozeUntil) return
            if (now - prefs.updateLastCheck < RECHECK_MS) {
                if (available != null) showDialog = true
                return
            }
        }
        checking = true
        try {
            val rel = withContext(Dispatchers.IO) {
                val server = app.serverVersion()
                if (server != null) AppUpdater.forVersion(server) else AppUpdater.latest()
            }
            prefs.updateLastCheck = now
            if (rel != null && AppUpdater.isNewer(rel.version, currentVersion(ctx))) {
                available = rel
                showDialog = true
            } else {
                available = null
                if (manual) app.message = UiMessage(R.string.update_none)
            }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            if (manual) app.message = UiMessage(R.string.update_failed)
        } finally {
            checking = false
        }
    }

    /** "Not now": no automatic reminder until tomorrow (Settings can still install it). */
    fun later() {
        prefs.updateSnoozeUntil = LocalDate.now().plusDays(1)
            .atStartOfDay(ZoneId.systemDefault()).toInstant().toEpochMilli()
        showDialog = false
    }

    fun openDialog() {
        if (available != null) showDialog = true
    }

    suspend fun install(ctx: Context) {
        val rel = available ?: return
        showDialog = false
        if (!ctx.packageManager.canRequestPackageInstalls()) {
            app.message = UiMessage(R.string.update_allow_install)
            try {
                ctx.startActivity(
                    Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.parse("package:" + ctx.packageName))
                )
            } catch (_: Exception) {
            }
            return
        }
        if (installing) return
        installing = true
        app.message = UiMessage(R.string.update_downloading)
        try {
            withContext(Dispatchers.IO) {
                val apk = AppUpdater.download(File(ctx.cacheDir, "updates"), rel)
                AppUpdater.checkArchive(ctx, apk, rel.version)
                AppUpdater.install(ctx, apk)
            }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            app.message = UiMessage(R.string.update_failed)
        } finally {
            installing = false
        }
    }

    fun installFailed() {
        app.message = UiMessage(R.string.update_failed)
    }

    private companion object {
        const val RECHECK_MS = 60L * 1000
    }
}
