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

import androidx.compose.foundation.gestures.detectDragGesturesAfterLongPress
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.foundation.lazy.LazyItemScope
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.zIndex

/**
 * Long-press drag reordering for a LazyColumn, without extra libraries.
 *
 * Keys are item ids; [groupOf] returns the section of an item (notes,
 * unchecked, checked): an item only moves inside its own section.
 * While dragging, [order] is the working order shown on screen.
 */
@Stable
class ReorderState(private val listState: LazyListState) {
    var draggingKey by mutableStateOf<String?>(null)
        private set
    var offset by mutableFloatStateOf(0f)
        private set
    val order = mutableStateListOf<String>()

    /** Current server order; refreshed on every composition. */
    var currentIds: List<String> = emptyList()
    var groupOf: (String) -> Int = { 0 }

    fun start(key: String) {
        order.clear()
        order.addAll(currentIds)
        offset = 0f
        draggingKey = key
    }

    fun drag(dy: Float) {
        val key = draggingKey ?: return
        offset += dy
        val visible = listState.layoutInfo.visibleItemsInfo
        val cur = visible.firstOrNull { it.key == key } ?: return
        val center = cur.offset + offset + cur.size / 2f
        val group = groupOf(key)
        val target = visible.firstOrNull { t ->
            val k = t.key
            k != key && k is String && k in order && groupOf(k) == group &&
                center > t.offset && center < t.offset + t.size
        } ?: return
        val from = order.indexOf(key)
        val to = order.indexOf(target.key as String)
        if (from < 0 || to < 0) return
        order.removeAt(from)
        order.add(to, key)
        // The item now sits where the target was: keep it under the finger.
        offset += (cur.offset - target.offset).toFloat()
    }

    /** Ends the drag; returns the new order if it changed, else null. */
    fun finish(): List<String>? {
        val result = order.toList()
        val changed = draggingKey != null && result != currentIds
        draggingKey = null
        offset = 0f
        return if (changed) result else null
    }
}

/**
 * Gesture for a reorderable row. Put it AFTER clickable() in the same
 * modifier chain: inner modifiers see events first, so the long-press drag
 * consumes the final "up" and the row is not also clicked.
 */
fun Modifier.reorderGesture(
    state: ReorderState,
    key: String,
    onStart: () -> Unit,
    onDrop: (List<String>) -> Unit,
): Modifier = pointerInput(state, key) {
    detectDragGesturesAfterLongPress(
        onDragStart = {
            state.start(key)
            onStart()
        },
        onDrag = { change, amount ->
            change.consume()
            state.drag(amount.y)
        },
        onDragEnd = { state.finish()?.let(onDrop) },
        onDragCancel = { state.finish()?.let(onDrop) },
    )
}

/** Lifts the dragged row above the others and moves it with the finger. */
fun LazyItemScope.reorderVisual(state: ReorderState, key: String, corner: Dp = 16.dp): Modifier =
    if (state.draggingKey == key) {
        Modifier
            .zIndex(1f)
            .graphicsLayer {
                translationY = state.offset
                scaleX = 1.02f
                scaleY = 1.02f
                shadowElevation = 12.dp.toPx()
                shape = RoundedCornerShape(corner)
                clip = true
            }
    } else {
        Modifier.animateItem()
    }
