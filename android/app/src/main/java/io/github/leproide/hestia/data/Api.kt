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

import org.json.JSONArray
import org.json.JSONObject
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URI
import java.net.URL
import java.net.URLEncoder

/** Error returned by the server ({"error":"code"}) or raised locally. */
/** [detail] is the JSON error body, when the server sent one. */
class ApiException(val code: String, val status: Int, val detail: JSONObject? = null) : Exception(code)

/** Result of a GET that supports ETag revalidation. */
sealed class Fetch<out T> {
    data class Fresh<T>(val value: T, val etag: String?) : Fetch<T>()
    data object NotModified : Fetch<Nothing>()
}

/**
 * Minimal blocking HTTP client on top of HttpURLConnection (no third-party
 * dependencies). Call only from a background dispatcher.
 */
class Api(baseUrl: String, private val token: String?) {

    private val base: String = normalizeBaseUrl(baseUrl)
        ?: throw ApiException("https_required", 0)

    companion object {
        private const val MAX_RESPONSE_BYTES = 4 * 1024 * 1024

        /** Returns "https://host[:port][/path]" without trailing slash, or null if not https. */
        fun normalizeBaseUrl(raw: String): String? {
            val trimmed = raw.trim().trimEnd('/')
            return try {
                val uri = URI(trimmed)
                if (!uri.scheme.equals("https", ignoreCase = true) || uri.host.isNullOrBlank()) return null
                if (uri.rawQuery != null || uri.rawFragment != null || uri.rawUserInfo != null) return null
                trimmed
            } catch (_: Exception) {
                null
            }
        }

        private fun seg(s: String): String = URLEncoder.encode(s, "UTF-8").replace("+", "%20")
    }

    private class Response(val status: Int, val body: String, val etag: String?)

    private class RawResponse(val status: Int, val bytes: ByteArray, val etag: String?)

    /** Low-level HTTP exchange. Throws ApiException for 4xx/5xx and redirects. */
    private fun exchange(
        method: String,
        path: String,
        body: ByteArray?,
        contentType: String?,
        etag: String?,
        accept: String,
        readTimeoutMs: Int = 20_000,
    ): RawResponse {
        val conn = URL(base + path).openConnection() as HttpURLConnection
        try {
            conn.requestMethod = method
            conn.connectTimeout = 10_000
            conn.readTimeout = readTimeoutMs
            conn.useCaches = false
            conn.instanceFollowRedirects = false
            conn.setRequestProperty("Accept", accept)
            if (token != null) conn.setRequestProperty("Authorization", "Bearer $token")
            if (etag != null) conn.setRequestProperty("If-None-Match", etag)
            if (body != null) {
                conn.doOutput = true
                conn.setRequestProperty("Content-Type", contentType ?: "application/octet-stream")
                conn.setFixedLengthStreamingMode(body.size)
                conn.outputStream.use { it.write(body) }
            }
            val status = conn.responseCode
            val stream = if (status >= 400) conn.errorStream else conn.inputStream
            val bytes = stream?.use { input ->
                val buf = java.io.ByteArrayOutputStream()
                val chunk = ByteArray(8192)
                var total = 0
                while (true) {
                    val n = input.read(chunk)
                    if (n < 0) break
                    total += n
                    if (total > MAX_RESPONSE_BYTES) throw IOException("response too large")
                    buf.write(chunk, 0, n)
                }
                buf.toByteArray()
            } ?: ByteArray(0)
            if (status >= 400) {
                val body = try {
                    JSONObject(String(bytes, Charsets.UTF_8))
                } catch (_: Exception) {
                    null
                }
                throw ApiException(body?.optString("error", "http_$status") ?: "http_$status", status, body)
            }
            if (status in 300..399 && status != 304) throw ApiException("unexpected_redirect", status)
            return RawResponse(status, bytes, conn.getHeaderField("ETag"))
        } finally {
            conn.disconnect()
        }
    }

    private fun request(method: String, path: String, body: JSONObject? = null, etag: String? = null): Response {
        // Always send a body with POST/PUT: some HttpURLConnection
        // implementations reject a POST without one.
        val payload = body ?: if (method == "POST" || method == "PUT") JSONObject() else null
        val r = exchange(
            method, path,
            payload?.toString()?.toByteArray(Charsets.UTF_8),
            "application/json; charset=utf-8", etag, "application/json",
        )
        return Response(r.status, String(r.bytes, Charsets.UTF_8), r.etag)
    }

    private fun obj(method: String, path: String, body: JSONObject? = null) =
        JSONObject(request(method, path, body).body)

    // ---- session ----

    /**
     * Exchanges a one-time pairing code (from the web UI QR code) for this
     * device's own API credential. No password or second factor is sent.
     */
    fun pair(code: String, deviceName: String): Pair<String, User> {
        val o = obj("POST", "/api/pair", JSONObject().put("code", code).put("name", deviceName).put("platform", "android"))
        val token = o.getString("token")
        if (!token.startsWith("hsd_")) throw ApiException("invalid_pairing_code", 0)
        return token to User.from(o.getJSONObject("user"))
    }

    fun logout() {
        request("POST", "/api/logout")
    }

    fun me(): User = User.from(obj("GET", "/api/me"))

    /** Version the server runs, or null if the server predates /api/version. */
    fun serverVersion(): String? = try {
        obj("GET", "/api/version").optString("version").ifEmpty { null }
    } catch (e: ApiException) {
        if (e.status == 404) null else throw e
    }

    fun changePassword(current: String, new: String) {
        request("POST", "/api/me/password", JSONObject().put("current", current).put("new", new))
    }

    fun directory(): List<PublicUser> {
        val arr = JSONArray(request("GET", "/api/users").body)
        return List(arr.length()) { PublicUser.from(arr.getJSONObject(it)) }
    }

    /**
     * Long-poll: returns the server revision as soon as something changes
     * (or after ~25 s). since = null returns the current revision at once.
     */
    fun changes(since: Long?): Long {
        val q = if (since == null) "" else "?since=$since"
        val r = exchange("GET", "/api/changes$q", null, null, null, "application/json", readTimeoutMs = 40_000)
        return JSONObject(String(r.bytes, Charsets.UTF_8)).getLong("rev")
    }

    // ---- lists ----

    fun lists(etag: String?): Fetch<List<ListSummary>> {
        val r = request("GET", "/api/lists", etag = etag)
        if (r.status == 304) return Fetch.NotModified
        val arr = JSONArray(r.body)
        return Fetch.Fresh(List(arr.length()) { ListSummary.from(arr.getJSONObject(it)) }, r.etag)
    }

    fun list(id: String, etag: String?): Fetch<ListFull> {
        val r = request("GET", "/api/lists/${seg(id)}", etag = etag)
        if (r.status == 304) return Fetch.NotModified
        return Fetch.Fresh(ListFull.from(JSONObject(r.body)), r.etag)
    }

    fun setFavorite(listId: String, favorite: Boolean) {
        request("PUT", "/api/lists/${seg(listId)}/favorite", JSONObject().put("favorite", favorite))
    }

    fun saveListOrder(listIds: List<String>) {
        request("POST", "/api/me/list-order", JSONObject().put("listIds", JSONArray(listIds)))
    }

    fun createList(name: String, color: String, visibleTo: List<String>): ListFull =
        ListFull.from(obj("POST", "/api/lists", JSONObject()
            .put("name", name).put("color", color).put("visibleTo", JSONArray(visibleTo))))

    fun updateList(id: String, name: String, color: String, visibleTo: List<String>?): ListFull {
        val body = JSONObject().put("name", name).put("color", color)
        if (visibleTo != null) body.put("visibleTo", JSONArray(visibleTo))
        return ListFull.from(obj("PUT", "/api/lists/${seg(id)}", body))
    }

    fun deleteList(id: String) {
        request("DELETE", "/api/lists/${seg(id)}")
    }

    fun addItem(listId: String, kind: String, text: String): ListFull =
        ListFull.from(obj("POST", "/api/lists/${seg(listId)}/items",
            JSONObject().put("kind", kind).put("text", text)))

    fun setDone(listId: String, itemId: String, done: Boolean): ListFull =
        ListFull.from(obj("PUT", "/api/lists/${seg(listId)}/items/${seg(itemId)}",
            JSONObject().put("done", done)))

    /**
     * [expected] is the text shown when the editor opened: if someone changed
     * it meanwhile the server answers 409 item_text_conflict (with
     * "currentText") and saves nothing.
     */
    fun editItem(listId: String, itemId: String, text: String, expected: String): ListFull {
        val path = "/api/lists/${seg(listId)}/items/${seg(itemId)}"
        return try {
            ListFull.from(obj("PUT", path, JSONObject().put("text", text).put("expectedText", expected)))
        } catch (e: ApiException) {
            // Servers older than 2.0.11 refuse the unknown field: save as
            // before, without the concurrent-edit check.
            if (e.status != 400 || e.code != "bad_json") throw e
            ListFull.from(obj("PUT", path, JSONObject().put("text", text)))
        }
    }

    fun deleteItem(listId: String, itemId: String): ListFull =
        ListFull.from(obj("DELETE", "/api/lists/${seg(listId)}/items/${seg(itemId)}"))

    fun reorder(listId: String, itemIds: List<String>): ListFull =
        ListFull.from(obj("POST", "/api/lists/${seg(listId)}/order",
            JSONObject().put("itemIds", JSONArray(itemIds))))

    fun clearDone(listId: String): ListFull =
        ListFull.from(obj("POST", "/api/lists/${seg(listId)}/clear-done"))

    // ---- profile & avatars ----

    fun updateMe(color: String?, displayName: String?): User {
        val b = JSONObject()
        if (color != null) b.put("color", color)
        if (displayName != null) b.put("displayName", displayName)
        return User.from(obj("PUT", "/api/me", b))
    }

    /** JPEG bytes of a user's avatar (null if they have none). */
    fun avatar(userId: String): ByteArray? = try {
        exchange("GET", "/api/users/${seg(userId)}/avatar", null, null, null, "image/jpeg").bytes
    } catch (e: ApiException) {
        if (e.status == 404) null else throw e
    }

    /** Uploads (jpeg != null) or removes an avatar; userId null = myself. */
    fun setAvatar(userId: String?, jpeg: ByteArray?): User {
        val path = if (userId == null) "/api/me/avatar" else "/api/admin/users/${seg(userId)}/avatar"
        val r = if (jpeg != null) exchange("PUT", path, jpeg, "image/jpeg", null, "application/json")
        else exchange("DELETE", path, null, null, null, "application/json")
        return User.from(JSONObject(String(r.bytes, Charsets.UTF_8)))
    }

    // ---- admin ----

    fun adminUsers(): List<User> {
        val arr = JSONArray(request("GET", "/api/admin/users").body)
        return List(arr.length()) { User.from(arr.getJSONObject(it)) }
    }

    /** Creates (id == null) or updates a user; only non-null fields are sent. */
    fun saveUser(id: String?, edit: UserEdit): User {
        val b = JSONObject()
            .put("username", edit.username)
            .put("displayName", edit.displayName)
            .put("isAdmin", edit.isAdmin)
            .put("active", edit.active)
            .put("canCreate", edit.canCreate)
            .put("canShare", edit.canShare)
            .put("canDeleteOthers", edit.canDeleteOthers)
            .put("mustChangePassword", edit.mustChangePassword)
        if (!edit.password.isNullOrEmpty()) b.put("password", edit.password)
        if (edit.color != null) b.put("color", edit.color)
        return if (id == null) User.from(obj("POST", "/api/admin/users", b))
        else User.from(obj("PUT", "/api/admin/users/${seg(id)}", b))
    }

    fun deleteUser(id: String) {
        request("DELETE", "/api/admin/users/${seg(id)}")
    }
}
