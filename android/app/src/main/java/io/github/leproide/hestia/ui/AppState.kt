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

import android.graphics.BitmapFactory
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import io.github.leproide.hestia.R
import io.github.leproide.hestia.data.Api
import io.github.leproide.hestia.data.ApiException
import io.github.leproide.hestia.data.Fetch
import io.github.leproide.hestia.data.ListFull
import io.github.leproide.hestia.data.ListSummary
import io.github.leproide.hestia.data.Prefs
import io.github.leproide.hestia.data.PublicUser
import io.github.leproide.hestia.data.ThemeMode
import io.github.leproide.hestia.data.User
import io.github.leproide.hestia.data.UserEdit
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import java.io.IOException

/** Navigation destinations. */
sealed interface Screen {
    data object Loading : Screen
    data object Login : Screen
    data class ChangePassword(val forced: Boolean) : Screen
    data object Lists : Screen
    data class ListDetail(val id: String) : Screen
    data class ListEditor(val id: String?) : Screen
    data object Users : Screen
    data class UserEditor(val id: String?) : Screen
    data object Settings : Screen
}

/** Server and code read from a pairing QR code / link. */
data class PairLink(val server: String, val code: String) {
    companion object {
        /** Parses "hestia://pair?v=1&s=https://host&c=CODE"; null if not one. */
        fun parse(raw: String?): PairLink? {
            if (raw == null || raw.length > 400) return null
            return try {
                val uri = java.net.URI(raw.trim())
                if (uri.scheme != "hestia" || uri.host != "pair") return null
                val q = (uri.rawQuery ?: return null).split('&').associate {
                    val kv = it.split('=', limit = 2)
                    java.net.URLDecoder.decode(kv[0], "UTF-8") to java.net.URLDecoder.decode(kv.getOrElse(1) { "" }, "UTF-8")
                }
                if (q["v"] != "1") return null
                val server = io.github.leproide.hestia.data.Api.normalizeBaseUrl(q["s"] ?: "") ?: return null
                val code = q["c"]?.trim().orEmpty()
                if (code.length !in 20..30) return null
                PairLink(server, code)
            } catch (_: Exception) {
                null
            }
        }
    }
}

/** Gives composables deep in the tree (e.g. avatars) access to the state. */
val LocalAppState = staticCompositionLocalOf<AppState?> { null }

/** A message for the snackbar: a string resource plus optional argument. */
data class UiMessage(val res: Int, val arg: String? = null)

/**
 * Single source of truth for the UI. Held by the Application so it survives
 * configuration changes. All suspend functions are called from composition
 * scopes (Main dispatcher); network work runs on Dispatchers.IO.
 */
class AppState(private val prefs: Prefs) {
    private val backStack = mutableStateListOf<Screen>(Screen.Loading)
    val screen: Screen get() = backStack.last()

    var me by mutableStateOf<User?>(null)
        private set
    var theme by mutableStateOf(prefs.theme)
        private set
    var serverUrl by mutableStateOf(prefs.serverUrl)
        private set
    var lastUsername by mutableStateOf(prefs.lastUsername)
        private set
    var busy by mutableStateOf(false)
        private set
    var message by mutableStateOf<UiMessage?>(null)

    /** True while the activity is visible: polling runs only then. */
    var foreground by mutableStateOf(false)

    var lists by mutableStateOf<List<ListSummary>>(emptyList())
        private set

    /** True while a refresh asked by the user (button / pull) is running. */
    var listsRefreshing by mutableStateOf(false)
        private set
    var detailRefreshing by mutableStateOf(false)
        private set
    private var listsEtag: String? = null

    var detail by mutableStateOf<ListFull?>(null)
        private set
    private var detailEtag: String? = null

    var users by mutableStateOf<List<User>>(emptyList())
        private set
    var directory by mutableStateOf<List<PublicUser>>(emptyList())
        private set

    private var token: String? = prefs.token

    /** Decoded avatars keyed by "userId:version"; a new version is a new key. */
    private val avatarCache = mutableStateMapOf<String, ImageBitmap>()
    private val avatarLoading = mutableSetOf<String>()

    /** Code of the last failed call (null after a successful one). */
    private var lastError: String? = null

    private fun api(): Api = Api(serverUrl, token)

    /**
     * Changes every time the app is paired, unpaired or signed out: work
     * started for one pairing (an update download, for example) checks it
     * before acting, so it is never applied to another server.
     */
    @Volatile
    var pairingGeneration: Long = 0L
        private set

    // ---- navigation ----

    fun navigate(s: Screen) {
        backStack.add(s)
    }

    /** Returns false when there is nothing to go back to (let the system close the app). */
    fun back(): Boolean {
        if (backStack.size <= 1) return false
        val cur = backStack.last()
        if (cur is Screen.ChangePassword && cur.forced) return false
        backStack.removeAt(backStack.lastIndex)
        return true
    }

    /** Switches between top-level tabs; the lists tab is always the root. */
    fun switchTop(s: Screen) {
        reset(Screen.Lists)
        if (s != Screen.Lists) backStack.add(s)
    }

    private fun reset(s: Screen) {
        backStack.clear()
        backStack.add(s)
    }

    fun changeTheme(t: ThemeMode) {
        prefs.theme = t
        theme = t
    }

    // ---- error handling ----

    /**
     * Runs [block] on the IO dispatcher. Errors are turned into a snackbar
     * message (or a forced navigation for session problems) and null is returned.
     */
    // [client] builds the HTTP client; pairing passes its own because no
    // server is stored yet (api() would refuse the empty address).
    private suspend fun <T> call(showBusy: Boolean = true, client: () -> Api = { api() }, block: (Api) -> T): T? {
        if (showBusy) busy = true
        lastError = null
        try {
            return withContext(Dispatchers.IO) { block(client()) }
        } catch (e: CancellationException) {
            // Screen left while the request was running: not an error.
            throw e
        } catch (e: ApiException) {
            lastError = e.code
            when (e.code) {
                "unauthorized" -> {
                    if (token != null) message = UiMessage(R.string.err_session)
                    dropSession()
                }
                "password_change_required" -> reset(Screen.ChangePassword(forced = true))
                else -> message = UiMessage(errorRes(e.code), e.code)
            }
        } catch (_: IOException) {
            lastError = "network"
            message = UiMessage(R.string.err_network)
        } catch (e: Exception) {
            message = UiMessage(R.string.err_generic, e.javaClass.simpleName)
        } finally {
            if (showBusy) busy = false
        }
        return null
    }

    private fun dropSession() {
        token = null
        prefs.token = null
        pairingGeneration++
        me = null
        lists = emptyList(); listsEtag = null
        detail = null; detailEtag = null
        users = emptyList(); directory = emptyList()
        reset(Screen.Login)
    }

    // ---- session ----

    /**
     * Version of the paired server (blocking call, use a background
     * dispatcher). Null when not signed in or when the server is older than
     * /api/version; network and session errors are thrown.
     */
    fun serverVersion(): String? {
        if (token == null || Api.normalizeBaseUrl(serverUrl) == null) return null
        return api().serverVersion()
    }

    /** Called at startup: restore the session if a token is stored. */
    suspend fun start() {
        if (token == null || Api.normalizeBaseUrl(serverUrl) == null) {
            reset(Screen.Login)
            return
        }
        val u = call(showBusy = false) { it.me() }
        if (u == null) {
            // Network error keeps the token: show the lists screen and retry there.
            if (token != null && screen == Screen.Loading) reset(Screen.Lists)
            return
        }
        me = u
        reset(if (u.mustChangePassword) Screen.ChangePassword(forced = true) else Screen.Lists)
    }

    /** Pairing data received from a hestia://pair link (pre-fills the form). */
    var pendingPair by mutableStateOf<PairLink?>(null)

    /** Pairs this device with the account that created [code] on [url]. */
    suspend fun pair(url: String, code: String, deviceName: String) {
        val base = Api.normalizeBaseUrl(url)
        if (base == null) {
            message = UiMessage(R.string.err_https)
            return
        }
        val res = call(client = { Api(base, null) }) {
            it.pair(code.trim(), deviceName.trim().ifEmpty { "Android" }.take(40))
        } ?: return
        serverUrl = base
        prefs.serverUrl = base
        token = res.first
        prefs.token = res.first
        pairingGeneration++
        lastUsername = res.second.username
        prefs.lastUsername = res.second.username
        pendingPair = null
        me = res.second
        reset(if (res.second.mustChangePassword) Screen.ChangePassword(forced = true) else Screen.Lists)
    }

    /**
     * Unpairs this device. The credential is always deleted from the phone;
     * the message says whether the server confirmed the revocation or the
     * device must still be revoked from the web UI.
     */
    suspend fun logout() {
        val revoked = call(showBusy = true) { it.logout() } != null
        val err = lastError
        if (err == "unauthorized") return // already revoked: call() dropped the session
        dropSession()
        message = if (revoked) UiMessage(R.string.unpaired) else UiMessage(R.string.logout_local_only)
    }

    suspend fun changePassword(current: String, new: String): Boolean {
        call { it.changePassword(current, new) } ?: return false
        message = UiMessage(R.string.password_changed)
        me = call(showBusy = false) { it.me() } ?: me
        if (backStack.size == 1) reset(Screen.Lists) else back()
        return true
    }

    // ---- lists ----

    suspend fun refreshLists(force: Boolean = false) {
        when (val r = call(showBusy = false) { it.lists(if (force) null else listsEtag) }) {
            is Fetch.Fresh -> { lists = r.value; listsEtag = r.etag }
            else -> Unit
        }
        if (me == null) me = call(showBusy = false) { it.me() }
    }

    /** User-initiated refresh: keeps the spinner visible for a moment. */
    suspend fun userRefreshLists() {
        if (listsRefreshing) return
        listsRefreshing = true
        val start = System.currentTimeMillis()
        try {
            refreshLists(force = true)
            val left = 600 - (System.currentTimeMillis() - start)
            if (left > 0) delay(left)
        } finally {
            listsRefreshing = false
        }
    }

    suspend fun userRefreshDetail(id: String) {
        if (detailRefreshing) return
        detailRefreshing = true
        val start = System.currentTimeMillis()
        try {
            detailEtag = null
            refreshDetail(id)
            val left = 600 - (System.currentTimeMillis() - start)
            if (left > 0) delay(left)
        } finally {
            detailRefreshing = false
        }
    }

    /**
     * Live sync: waits on the server's long-poll and, whenever anything is
     * saved by anyone, refetches what is on screen (ETags keep it cheap).
     * Runs while the app is visible and signed in; errors only cause a pause.
     */
    suspend fun syncLoop() {
        var since: Long? = null
        while (true) {
            val started = System.currentTimeMillis()
            val rev = try {
                withContext(Dispatchers.IO) { api().changes(since) }
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                delay(10_000)
                continue
            }
            // First answer = new baseline: refresh too, so changes saved
            // between the screen load and the baseline are not missed.
            if (since == null || rev != since) {
                refreshLists()
                (screen as? Screen.ListDetail)?.let { refreshDetail(it.id) }
            }
            val quick = System.currentTimeMillis() - started < 2_000
            val unchanged = since != null && rev == since
            since = rev
            // Server busy (answered at once without changes): back off.
            if (quick && unchanged) delay(5_000)
        }
    }

    /** Stars / unstars a list for me; favourites go to the top at once. */
    suspend fun toggleFavorite(listId: String) {
        val cur = lists.firstOrNull { it.id == listId } ?: return
        val updated = lists.map { if (it.id == listId) it.copy(favorite = !cur.favorite) else it }
        lists = updated.filter { it.favorite } + updated.filter { !it.favorite }
        call(showBusy = false) { it.setFavorite(listId, !cur.favorite) }
        refreshLists(force = true)
    }

    /** Saves my personal order of the home screen (shown at once). */
    suspend fun reorderLists(listIds: List<String>) {
        val byId = lists.associateBy { it.id }
        lists = listIds.mapNotNull { byId[it] } + lists.filter { it.id !in listIds }
        call(showBusy = false) { it.saveListOrder(listIds) }
        refreshLists(force = true)
    }

    fun openList(id: String) {
        if (detail?.summary?.id != id) {
            detail = null
            detailEtag = null
        }
        navigate(Screen.ListDetail(id))
    }

    suspend fun refreshDetail(id: String) {
        val etag = if (detail?.summary?.id == id) detailEtag else null
        when (val r = call(showBusy = false) { it.list(id, etag) }) {
            is Fetch.Fresh -> { detail = r.value; detailEtag = r.etag }
            null -> if (lastError == "not_found") {
                // Deleted or no longer shared with us.
                detail = null
                listsEtag = null
                reset(Screen.Lists)
            }
            else -> Unit
        }
    }

    /** Applies a list returned by a mutation and invalidates caches. */
    private fun applyList(l: ListFull?) {
        if (l == null) return
        detail = l
        detailEtag = null
        listsEtag = null
    }

    suspend fun addItem(listId: String, kind: String, text: String): Boolean {
        val l = call(showBusy = false) { it.addItem(listId, kind, text) } ?: return false
        applyList(l)
        return true
    }

    suspend fun toggle(listId: String, itemId: String, done: Boolean) =
        applyList(call(showBusy = false) { it.setDone(listId, itemId, done) })

    /** A text edit refused because the item changed meanwhile. */
    data class TextConflict(val listId: String, val itemId: String, val mine: String, val current: String)

    var textConflict by mutableStateOf<TextConflict?>(null)

    /**
     * Saves a new text for an item; [expected] is the text the user saw. On
     * a conflict nothing is saved: [textConflict] keeps the draft and the
     * current text so the screen can let the user choose.
     */
    suspend fun editItem(listId: String, itemId: String, text: String, expected: String) {
        var current: String? = null
        val l = call {
            try {
                it.editItem(listId, itemId, text, expected)
            } catch (e: ApiException) {
                if (e.code != "item_text_conflict" || e.detail == null) throw e
                current = e.detail.optString("currentText")
                null
            }
        }
        val cur = current
        if (cur != null) {
            textConflict = TextConflict(listId, itemId, text, cur)
            refreshDetail(listId)
        } else {
            applyList(l)
        }
    }

    suspend fun deleteItem(listId: String, itemId: String) =
        applyList(call(showBusy = false) { it.deleteItem(listId, itemId) })

    suspend fun clearDone(listId: String) = applyList(call { it.clearDone(listId) })

    /** Shows the new order at once, then saves it (server result wins). */
    suspend fun reorderItems(listId: String, itemIds: List<String>) {
        detail?.takeIf { it.summary.id == listId }?.let { cur ->
            val byId = cur.items.associateBy { it.id }
            val moved = itemIds.mapNotNull { byId[it] }
            val rest = cur.items.filter { it.id !in itemIds }
            detail = cur.copy(items = moved + rest)
        }
        val l = call(showBusy = false) { it.reorder(listId, itemIds) }
        if (l != null) {
            applyList(l)
        } else {
            detailEtag = null
            refreshDetail(listId)
        }
    }

    suspend fun loadDirectory() {
        val u = me ?: return
        if (!u.canShare && !u.isAdmin) return
        directory = call(showBusy = false) { it.directory() } ?: directory
    }

    suspend fun saveList(id: String?, name: String, color: String, visibleTo: List<String>?): Boolean {
        val l = call {
            if (id == null) it.createList(name, color, visibleTo ?: emptyList())
            else it.updateList(id, name, color, visibleTo)
        } ?: return false
        applyList(l)
        refreshLists(force = true)
        if (id == null) {
            backStack.removeAt(backStack.lastIndex)
            navigate(Screen.ListDetail(l.summary.id))
        } else {
            back()
        }
        message = UiMessage(R.string.saved)
        return true
    }

    suspend fun deleteList(id: String) {
        call { it.deleteList(id) } ?: return
        detail = null
        refreshLists(force = true)
        reset(Screen.Lists)
    }

    // ---- admin ----

    suspend fun refreshUsers() {
        users = call(showBusy = false) { it.adminUsers() } ?: users
    }

    /** Saves a user; returns the saved user or null on error. */
    suspend fun saveUser(id: String?, edit: UserEdit): User? {
        val u = call { it.saveUser(id, edit) } ?: return null
        refreshUsers()
        if (u.id == me?.id) me = u
        return u
    }

    suspend fun deleteUser(id: String) {
        call { it.deleteUser(id) } ?: return
        refreshUsers()
        back()
    }

    fun loginScreenDefaults(): Pair<String, String> = serverUrl to lastUsername

    // ---- profile & avatars ----

    fun avatarFor(userId: String, version: Long): ImageBitmap? =
        if (version <= 0) null else avatarCache["$userId:$version"]

    /** Downloads and decodes an avatar once per version (errors are silent). */
    suspend fun loadAvatar(userId: String, version: Long) {
        if (version <= 0 || token == null) return
        val key = "$userId:$version"
        if (key in avatarCache || !avatarLoading.add(key)) return
        try {
            val bmp = withContext(Dispatchers.IO) {
                val bytes = api().avatar(userId) ?: return@withContext null
                BitmapFactory.decodeByteArray(bytes, 0, bytes.size)?.asImageBitmap()
            }
            if (bmp != null) {
                // Drop older versions of the same user.
                avatarCache.keys.filter { it.startsWith("$userId:") }.forEach { avatarCache.remove(it) }
                avatarCache[key] = bmp
            }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            // Missing avatar or network error: the initial is shown instead.
        } finally {
            avatarLoading.remove(key)
        }
    }

    private fun applyUser(u: User) {
        if (u.id == me?.id) me = u
        users = users.map { if (it.id == u.id) u else it }
        // Lists embed users: refetch them so new colours/avatars show up.
        listsEtag = null
        detailEtag = null
    }

    /** Changes my avatar colour. */
    suspend fun changeMyColor(color: String) {
        val u = call(showBusy = false) { it.updateMe(color, null) } ?: return
        applyUser(u)
        refreshLists(force = true)
    }

    /** Uploads (jpeg != null) or removes an avatar; userId null = myself. */
    suspend fun changeAvatar(userId: String?, jpeg: ByteArray?) {
        val u = call { it.setAvatar(userId, jpeg) } ?: return
        applyUser(u)
        refreshLists(force = true)
    }
}

/** Maps a server error code to a user-facing string resource. */
fun errorRes(code: String): Int = when (code) {
    "invalid_credentials" -> R.string.err_invalid_credentials
    "invalid_pairing_code" -> R.string.err_pairing_code
    "too_many_devices" -> R.string.err_limit
    "web_only", "mfa_setup_required" -> R.string.err_web_only
    "too_many_attempts" -> R.string.err_too_many
    "https_required" -> R.string.err_https
    "password_too_short" -> R.string.err_password_too_short
    "wrong_password" -> R.string.err_wrong_password
    "username_taken" -> R.string.err_username_taken
    "invalid_username" -> R.string.err_invalid_username
    "last_admin" -> R.string.err_last_admin
    "forbidden", "not_owner", "share_not_allowed", "create_not_allowed", "delete_not_allowed" -> R.string.err_forbidden
    "not_found" -> R.string.err_not_found
    "password_unchanged" -> R.string.err_password_unchanged
    "invalid_text" -> R.string.err_invalid_text
    "invalid_name", "invalid_display_name" -> R.string.err_invalid_name
    "invalid_image", "jpeg_required", "body_too_large" -> R.string.err_invalid_image
    "cannot_disable_self", "cannot_delete_self" -> R.string.err_self
    "too_many_users", "too_many_lists", "too_many_items", "storage_full" -> R.string.err_limit
    else -> R.string.err_generic
}
