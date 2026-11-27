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

/** Reads an optional string, mapping JSON null / missing to null. */
private fun JSONObject.str(key: String): String? =
    if (isNull(key)) null else optString(key).takeIf { it.isNotEmpty() }

private inline fun <T> JSONArray?.mapObjects(f: (JSONObject) -> T): List<T> =
    if (this == null) emptyList() else List(length()) { f(getJSONObject(it)) }

data class PublicUser(
    val id: String,
    val username: String,
    val displayName: String,
    val color: String? = null,
    val avatarVersion: Long = 0,
) {
    companion object {
        fun from(o: JSONObject) = PublicUser(
            o.getString("id"), o.getString("username"), o.getString("displayName"),
            o.str("color"), o.optLong("avatarVersion"),
        )
    }
}

data class User(
    val id: String,
    val username: String,
    val displayName: String,
    val isAdmin: Boolean,
    val active: Boolean,
    val canCreate: Boolean,
    val canShare: Boolean,
    val canDeleteOthers: Boolean,
    val mustChangePassword: Boolean,
    val lastLogin: String?,
    val color: String?,
    val avatarVersion: Long,
) {
    fun toPublic() = PublicUser(id, username, displayName, color, avatarVersion)

    companion object {
        fun from(o: JSONObject) = User(
            id = o.getString("id"),
            username = o.getString("username"),
            displayName = o.getString("displayName"),
            isAdmin = o.optBoolean("isAdmin"),
            active = o.optBoolean("active"),
            canCreate = o.optBoolean("canCreate"),
            canShare = o.optBoolean("canShare"),
            canDeleteOthers = o.optBoolean("canDeleteOthers"),
            mustChangePassword = o.optBoolean("mustChangePassword"),
            lastLogin = o.str("lastLogin"),
            color = o.str("color"),
            avatarVersion = o.optLong("avatarVersion"),
        )
    }
}

/** Editable fields of a user in the admin form. */
data class UserEdit(
    val username: String = "",
    val displayName: String = "",
    val password: String? = null,
    val isAdmin: Boolean = false,
    val active: Boolean = true,
    val canCreate: Boolean = true,
    val canShare: Boolean = true,
    val canDeleteOthers: Boolean = false,
    val mustChangePassword: Boolean = true,
    val color: String? = null,
) {
    companion object {
        fun of(u: User) = UserEdit(u.username, u.displayName, null, u.isAdmin, u.active,
            u.canCreate, u.canShare, u.canDeleteOthers, u.mustChangePassword, u.color)
    }
}

data class ListSummary(
    val id: String,
    val name: String,
    val color: String,
    val owner: PublicUser,
    val visibleTo: List<PublicUser>,
    val total: Int,
    val done: Int,
    val notes: Int,
    val version: Long,
    val updatedAt: String,
    val canManage: Boolean,
    val canDelete: Boolean,
    val favorite: Boolean = false,
) {
    companion object {
        fun from(o: JSONObject) = ListSummary(
            id = o.getString("id"),
            name = o.getString("name"),
            color = o.optString("color", "blue"),
            owner = PublicUser.from(o.getJSONObject("owner")),
            visibleTo = o.optJSONArray("visibleTo").mapObjects { PublicUser.from(it) },
            total = o.optInt("total"),
            done = o.optInt("done"),
            notes = o.optInt("notes"),
            version = o.optLong("version"),
            updatedAt = o.optString("updatedAt"),
            canManage = o.optBoolean("canManage"),
            canDelete = o.optBoolean("canDelete"),
            favorite = o.optBoolean("favorite"),
        )
    }
}

data class Item(
    val id: String,
    val kind: String,
    val text: String,
    val done: Boolean,
    val doneByName: String?,
    val createdByName: String,
) {
    val isNote: Boolean get() = kind == "note"

    companion object {
        fun from(o: JSONObject) = Item(
            id = o.getString("id"),
            kind = o.getString("kind"),
            text = o.getString("text"),
            done = o.optBoolean("done"),
            doneByName = o.str("doneByName"),
            createdByName = o.optString("createdByName"),
        )
    }
}

data class ListFull(val summary: ListSummary, val items: List<Item>) {
    companion object {
        fun from(o: JSONObject) = ListFull(ListSummary.from(o), o.optJSONArray("items").mapObjects { Item.from(it) })
    }
}

/** List colours accepted by the server. */
val LIST_COLORS = listOf("blue", "orange", "yellow", "green", "purple", "red", "teal", "gray")
