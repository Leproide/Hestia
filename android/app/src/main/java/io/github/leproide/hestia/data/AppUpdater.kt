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
package io.github.leproide.hestia.data

import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInstaller
import android.os.Build
import io.github.leproide.hestia.UpdateInstallReceiver
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.io.FileOutputStream
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.URL
import java.security.MessageDigest

/**
 * In-app updates from the GitHub releases of the project. Blocking calls:
 * use them from a background dispatcher.
 *
 * Which version to install comes from the paired Hestia server (the app
 * follows its server, see UpdateState); the GitHub API is only a fallback
 * for servers older than 2.0.8. The files are always downloaded from this
 * project's own release.
 *
 * Trust: the APK comes over HTTPS from the project's release page and must
 * match the SHA-256 listed in that release's SHA256SUMS; Android then
 * installs it only if it is signed with the same key as the installed app,
 * and always asks the user to confirm.
 */
object AppUpdater {
    const val REPO = "Leproide/Hestia"
    private const val LATEST_API = "https://api.github.com/repos/$REPO/releases/latest"
    private const val DOWNLOAD_PREFIX = "https://github.com/$REPO/releases/download/"
    private const val MAX_APK_BYTES = 150L * 1024 * 1024
    private const val MAX_TEXT_BYTES = 1024 * 1024

    data class Release(
        val version: String,
        val notes: String,
        val apkName: String,
        val apkUrl: String,
        val sumsUrl: String,
    )

    class UpdateException(val reason: String) : Exception(reason)

    private val versionRe = Regex("""^v?(\d{1,4})\.(\d{1,4})\.(\d{1,4})$""")

    fun parseVersion(v: String): List<Int>? =
        versionRe.matchEntire(v.trim())?.groupValues?.drop(1)?.map { it.toInt() }

    /** True if [remote] is a strictly higher MAJOR.MINOR.PATCH than [local]. */
    fun isNewer(remote: String, local: String): Boolean {
        val r = parseVersion(remote) ?: return false
        val l = parseVersion(local) ?: return false
        for (i in 0..2) if (r[i] != l[i]) return r[i] > l[i]
        return false
    }

    private fun open(url: String, accept: String): HttpURLConnection {
        val u = URL(url)
        if (u.protocol != "https") throw UpdateException("https_required")
        val c = u.openConnection() as HttpURLConnection
        c.connectTimeout = 15_000
        c.readTimeout = 30_000
        // GitHub redirects downloads to its storage host; HttpURLConnection
        // never follows a redirect that changes protocol, so it stays HTTPS.
        c.instanceFollowRedirects = true
        c.setRequestProperty("Accept", accept)
        c.setRequestProperty("User-Agent", "Hestia-Android")
        return c
    }

    private fun readLimited(input: InputStream, limit: Int): ByteArray {
        val out = java.io.ByteArrayOutputStream()
        val buf = ByteArray(16 * 1024)
        while (true) {
            val n = input.read(buf)
            if (n < 0) break
            out.write(buf, 0, n)
            if (out.size() > limit) throw UpdateException("too_large")
        }
        return out.toByteArray()
    }

    private fun readText(url: String, accept: String): String {
        val c = open(url, accept)
        try {
            if (c.responseCode != 200) throw UpdateException("http_${c.responseCode}")
            return String(c.inputStream.use { readLimited(it, MAX_TEXT_BYTES) }, Charsets.UTF_8)
        } finally {
            c.disconnect()
        }
    }

    /**
     * Release files of [version] (no API call: release downloads are plain
     * links). Null if [version] is not MAJOR.MINOR.PATCH.
     */
    fun forVersion(version: String): Release? {
        val v = version.trim().removePrefix("v")
        if (parseVersion(v) == null) return null
        val apkName = "hestia-android-$v.apk"
        val base = "${DOWNLOAD_PREFIX}v$v/"
        return Release(v, "", apkName, base + apkName, base + "SHA256SUMS")
    }

    /** Latest published (non-draft, non-prerelease) release with an APK, or null. */
    fun latest(): Release? {
        val j = JSONObject(readText(LATEST_API, "application/vnd.github+json"))
        if (j.optBoolean("draft") || j.optBoolean("prerelease")) return null
        val version = j.optString("tag_name").removePrefix("v")
        if (parseVersion(version) == null) return null
        val apkName = "hestia-android-$version.apk"
        var apkUrl = ""
        var sumsUrl = ""
        val assets = j.optJSONArray("assets") ?: JSONArray()
        for (i in 0 until assets.length()) {
            val a = assets.optJSONObject(i) ?: continue
            when (a.optString("name")) {
                apkName -> apkUrl = a.optString("browser_download_url")
                "SHA256SUMS" -> sumsUrl = a.optString("browser_download_url")
            }
        }
        // Only files of this project's own releases.
        if (!apkUrl.startsWith(DOWNLOAD_PREFIX) || !sumsUrl.startsWith(DOWNLOAD_PREFIX)) return null
        return Release(version, j.optString("body").take(2000), apkName, apkUrl, sumsUrl)
    }

    /** Downloads the APK into [dir] and checks it against SHA256SUMS. */
    fun download(dir: File, rel: Release): File {
        val sums = readText(rel.sumsUrl, "application/octet-stream")
        val want = sums.lineSequence()
            .map { it.trim().split(Regex("\\s+"), limit = 2) }
            .firstOrNull { it.size == 2 && it[1].removePrefix("*") == rel.apkName }
            ?.get(0)?.lowercase()
        if (want == null || !Regex("^[0-9a-f]{64}$").matches(want)) throw UpdateException("checksum_missing")
        dir.mkdirs()
        val out = File(dir, "hestia-update.apk")
        out.delete()
        val c = open(rel.apkUrl, "application/octet-stream")
        try {
            if (c.responseCode != 200) throw UpdateException("http_${c.responseCode}")
            if (c.contentLengthLong > MAX_APK_BYTES) throw UpdateException("too_large")
            val md = MessageDigest.getInstance("SHA-256")
            var total = 0L
            c.inputStream.use { input ->
                FileOutputStream(out).use { fo ->
                    val buf = ByteArray(64 * 1024)
                    while (true) {
                        val n = input.read(buf)
                        if (n < 0) break
                        total += n
                        if (total > MAX_APK_BYTES) throw UpdateException("too_large")
                        md.update(buf, 0, n)
                        fo.write(buf, 0, n)
                    }
                }
            }
            val got = md.digest().joinToString("") { "%02x".format(it) }
            if (got != want) throw UpdateException("checksum_mismatch")
            return out
        } catch (e: Exception) {
            out.delete()
            throw e
        } finally {
            c.disconnect()
        }
    }

    /** Deletes downloaded updates (the system installer keeps its own copy). */
    fun cleanup(dir: File) {
        dir.deleteRecursively()
    }

    /** The downloaded file must be this app, at the announced version. */
    fun checkArchive(ctx: Context, apk: File, version: String) {
        @Suppress("DEPRECATION")
        val info = ctx.packageManager.getPackageArchiveInfo(apk.path, 0)
            ?: throw UpdateException("bad_apk")
        if (info.packageName != ctx.packageName || info.versionName != version) throw UpdateException("bad_apk")
    }

    /**
     * Hands the APK to the system installer. The user always confirms
     * (UpdateInstallReceiver shows the system dialog); Android refuses an
     * APK signed with a different key.
     */
    fun install(ctx: Context, apk: File) {
        val installer = ctx.packageManager.packageInstaller
        val params = PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL)
        params.setAppPackageName(ctx.packageName)
        val id = installer.createSession(params)
        val session = installer.openSession(id)
        try {
            session.openWrite("hestia.apk", 0, apk.length()).use { os ->
                apk.inputStream().use { it.copyTo(os) }
                session.fsync(os)
            }
            val intent = Intent(ctx, UpdateInstallReceiver::class.java).setPackage(ctx.packageName)
            // MUTABLE is required: the installer adds the status extras.
            val flags = PendingIntent.FLAG_UPDATE_CURRENT or
                (if (Build.VERSION.SDK_INT >= 31) PendingIntent.FLAG_MUTABLE else 0)
            val pending = PendingIntent.getBroadcast(ctx, id, intent, flags)
            session.commit(pending.intentSender)
        } catch (e: Exception) {
            session.abandon()
            throw e
        } finally {
            session.close()
            apk.delete()
        }
    }
}
