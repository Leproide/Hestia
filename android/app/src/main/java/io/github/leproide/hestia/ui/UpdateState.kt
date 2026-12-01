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
import kotlinx.coroutines.NonCancellable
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
            // Leftovers of an interrupted or refused download.
            if (!installing) withContext(Dispatchers.IO) { AppUpdater.cleanup(updatesDir(ctx)) }
            val gen = app.pairingGeneration
            val rel = withContext(Dispatchers.IO) { target(ctx) }
            if (app.pairingGeneration != gen) {
                // Paired to another server meanwhile: this answer is not valid.
                available = null
                return
            }
            prefs.updateLastCheck = now
            available = rel
            if (rel != null) showDialog = true
            else if (manual) app.message = UiMessage(R.string.update_none)
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            // Never keep an older proposal after a failed check.
            available = null
            if (manual) app.message = UiMessage(R.string.update_failed)
        } finally {
            checking = false
        }
    }

    /**
     * The release to offer now, or null (blocking): the version of the
     * paired server if it is newer than the app; GitHub's latest release for
     * servers older than 2.0.8 and for an app that is not paired.
     */
    private fun target(ctx: Context): AppUpdater.Release? {
        val server = app.serverVersion()
        val rel = if (server != null) AppUpdater.forVersion(server) else AppUpdater.latest()
        return rel?.takeIf { AppUpdater.isNewer(it.version, currentVersion(ctx)) }
    }

    private fun updatesDir(ctx: Context) = File(ctx.cacheDir, "updates")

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
        val dir = updatesDir(ctx)
        try {
            // The proposal may be stale (other server paired, server updated
            // or rolled back since): ask again right before installing.
            val gen = app.pairingGeneration
            val fresh = withContext(Dispatchers.IO) { target(ctx) }
            if (fresh == null || fresh.version != rel.version) {
                available = fresh
                app.message = UiMessage(if (fresh != null) R.string.update_changed else R.string.update_none)
                return
            }
            val handed = withContext(Dispatchers.IO) {
                val apk = AppUpdater.download(dir, fresh)
                AppUpdater.checkArchive(ctx, apk, fresh.version)
                // Paired, unpaired or signed out during the download: this
                // version was chosen for another server, do not install it.
                if (app.pairingGeneration != gen) return@withContext false
                AppUpdater.install(ctx, apk) // deletes the APK once handed over
                true
            }
            if (!handed) {
                available = null
                app.message = UiMessage(R.string.update_changed)
            }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            app.message = UiMessage(R.string.update_failed)
        } finally {
            // Nothing is kept in the cache: the system installer has its own
            // copy, and a refused or partial download is useless.
            withContext(NonCancellable + Dispatchers.IO) { AppUpdater.cleanup(dir) }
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
