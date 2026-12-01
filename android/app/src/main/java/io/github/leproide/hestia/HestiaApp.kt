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

import android.app.Application
import io.github.leproide.hestia.data.Prefs
import io.github.leproide.hestia.ui.AppState
import io.github.leproide.hestia.ui.UpdateState

/** Holds the app state so it survives activity recreation (rotation, language change). */
class HestiaApp : Application() {
    lateinit var state: AppState
        private set
    lateinit var updates: UpdateState
        private set

    override fun onCreate() {
        super.onCreate()
        val prefs = Prefs(this)
        state = AppState(prefs)
        updates = UpdateState(prefs, state)
    }
}
