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

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledIconButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import io.github.leproide.hestia.R
import io.github.leproide.hestia.data.Item
import io.github.leproide.hestia.ui.AppState
import io.github.leproide.hestia.ui.AvatarStack
import io.github.leproide.hestia.ui.ChipLabel
import io.github.leproide.hestia.ui.ReorderState
import io.github.leproide.hestia.ui.reorderGesture
import io.github.leproide.hestia.ui.reorderVisual
import androidx.compose.foundation.lazy.LazyItemScope
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.runtime.SideEffect
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.zIndex
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import io.github.leproide.hestia.ui.ConfirmDialog
import io.github.leproide.hestia.ui.IconBtn
import io.github.leproide.hestia.ui.Screen
import io.github.leproide.hestia.ui.theme.LocalHestiaColors
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

@Composable
fun ListDetailScreen(state: AppState, id: String) {
    val scope = rememberCoroutineScope()
    val list = state.detail?.takeIf { it.summary.id == id }
    var confirmDelete by remember { mutableStateOf(false) }
    var editing by remember { mutableStateOf<Item?>(null) }
    // Text shown in the editor and text it is compared with on save
    // (different from the item's after a conflict: the user's draft and the
    // version they have now seen).
    var editDraft by remember { mutableStateOf<Pair<String, String>?>(null) }
    val listState = rememberLazyListState()
    val reorder = remember(id) { ReorderState(listState) }
    val haptic = LocalHapticFeedback.current

    // Live updates come from AppState.syncLoop (long-poll); this slower
    // poll is a safety net. An unchanged list costs only a 304 response.
    LaunchedEffect(id, state.foreground) {
        if (!state.foreground) return@LaunchedEffect
        while (true) {
            state.refreshDetail(id)
            delay(30_000)
        }
    }

    Scaffold(
        topBar = {
            TopAppBar(
                title = { Text(list?.summary?.name ?: "", maxLines = 1, overflow = TextOverflow.Ellipsis) },
                navigationIcon = { IconBtn(R.drawable.ic_back, stringResource(R.string.back), { state.back() }) },
                actions = {
                    if (list != null) {
                        if (list.items.any { it.done }) {
                            IconBtn(R.drawable.ic_sweep, stringResource(R.string.clear_done),
                                { scope.launch { state.clearDone(id) } })
                        }
                        IconBtn(R.drawable.ic_edit, stringResource(R.string.edit_list),
                            { state.navigate(Screen.ListEditor(id)) })
                        if (list.summary.canDelete) {
                            IconBtn(R.drawable.ic_delete, stringResource(R.string.delete_list), { confirmDelete = true })
                        }
                    }
                },
            )
        },
        bottomBar = { AddBar(state, id, enabled = list != null) },
    ) { pad ->
        if (list == null) {
            Box(Modifier.fillMaxSize().padding(pad), contentAlignment = Alignment.Center) { CircularProgressIndicator() }
            return@Scaffold
        }
        // While dragging, show the working order; otherwise the server's.
        val baseIds = list.items.map { it.id }
        val byId = list.items.associateBy { it.id }
        val shownItems = if (reorder.draggingKey != null) {
            reorder.order.mapNotNull { byId[it] } + list.items.filter { it.id !in reorder.order }
        } else {
            list.items
        }
        SideEffect {
            reorder.currentIds = baseIds
            reorder.groupOf = { k -> byId[k]?.let { if (it.isNote) 0 else if (it.done) 2 else 1 } ?: -1 }
        }
        val notes = shownItems.filter { it.isNote }
        val todo = shownItems.filter { !it.isNote && !it.done }
        val done = shownItems.filter { !it.isNote && it.done }
        val onDrop: (List<String>) -> Unit = { ids -> scope.launch { state.reorderItems(id, ids) } }
        val onDragStart = { haptic.performHapticFeedback(HapticFeedbackType.LongPress) }
        val res = LocalContext.current.resources
        val people = listOf(list.summary.owner) + list.summary.visibleTo

        PullToRefreshBox(
            isRefreshing = state.detailRefreshing,
            onRefresh = { scope.launch { state.userRefreshDetail(id) } },
            modifier = Modifier.fillMaxSize().padding(pad),
        ) {
        LazyColumn(
            Modifier.fillMaxSize(),
            state = listState,
            contentPadding = PaddingValues(horizontal = 20.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            item {
                Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.padding(bottom = 8.dp)) {
                    AvatarStack(people, size = 24.dp)
                    Spacer(Modifier.width(6.dp))
                    Text(
                        res.getQuantityString(R.plurals.visible_people, people.size, people.size) + " · " +
                            stringResource(R.string.done_count, list.summary.done, list.summary.total),
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
            if (list.items.isEmpty()) {
                item {
                    Text(stringResource(R.string.empty_list), color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(vertical = 24.dp))
                }
            }
            items(notes, key = { it.id }) { item ->
                NoteRow(
                    item,
                    onEdit = { editing = item },
                    itemModifier = reorderVisual(reorder, item.id),
                    gesture = Modifier.reorderGesture(reorder, item.id, onDragStart, onDrop),
                )
            }
            items(todo, key = { it.id }) { item ->
                CheckRow(
                    item,
                    onToggle = { scope.launch { state.toggle(id, item.id, !item.done) } },
                    onEdit = { editing = item },
                    itemModifier = reorderVisual(reorder, item.id),
                    gesture = Modifier.reorderGesture(reorder, item.id, onDragStart, onDrop),
                )
            }
            if (done.isNotEmpty()) {
                item {
                    Text(
                        stringResource(R.string.completed_header, done.size).uppercase(),
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(top = 14.dp, start = 4.dp),
                    )
                }
                items(done, key = { it.id }) { item ->
                    CheckRow(
                        item,
                        onToggle = { scope.launch { state.toggle(id, item.id, !item.done) } },
                        onEdit = { editing = item },
                        itemModifier = reorderVisual(reorder, item.id),
                        gesture = Modifier.reorderGesture(reorder, item.id, onDragStart, onDrop),
                    )
                }
            }
        }
        }
    }

    if (confirmDelete && list != null) {
        ConfirmDialog(
            text = stringResource(R.string.delete_list_confirm, list.summary.name),
            confirmLabel = stringResource(R.string.delete),
            onConfirm = { confirmDelete = false; scope.launch { state.deleteList(id) } },
            onDismiss = { confirmDelete = false },
        )
    }
    editing?.let { item ->
        val (initial, expected) = editDraft ?: (item.text to item.text)
        EditItemDialog(
            item = item,
            initial = initial,
            onSave = { text ->
                editing = null; editDraft = null
                scope.launch { state.editItem(id, item.id, text, expected) }
            },
            onDelete = { editing = null; editDraft = null; scope.launch { state.deleteItem(id, item.id) } },
            onDismiss = { editing = null; editDraft = null },
        )
    }
    state.textConflict?.takeIf { it.listId == id }?.let { cf ->
        TextConflictDialog(
            mine = cf.mine,
            current = cf.current,
            onKeepCurrent = { state.textConflict = null },
            onEditMine = {
                state.textConflict = null
                val item = list?.items?.firstOrNull { it.id == cf.itemId }
                if (item != null) {
                    editDraft = cf.mine to cf.current
                    editing = item
                }
            },
            onSaveMine = {
                state.textConflict = null
                scope.launch { state.editItem(id, cf.itemId, cf.mine, cf.current) }
            },
        )
    }
}

@Composable
private fun NoteRow(item: Item, onEdit: () -> Unit, itemModifier: Modifier, gesture: Modifier) {
    val c = LocalHestiaColors.current
    Surface(
        color = c.noteBg,
        shape = RoundedCornerShape(16.dp),
        border = BorderStroke(1.dp, c.noteBorder),
        modifier = itemModifier.fillMaxWidth().clickable(onClick = onEdit).then(gesture),
    ) {
        Row(Modifier.padding(horizontal = 16.dp, vertical = 14.dp)) {
            Icon(painterResource(R.drawable.ic_note), null, tint = c.noteMeta, modifier = Modifier.size(20.dp))
            Spacer(Modifier.width(12.dp))
            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(item.text, color = c.noteText, style = MaterialTheme.typography.bodyLarge)
                Text(stringResource(R.string.note_by, item.createdByName), color = c.noteMeta,
                    style = MaterialTheme.typography.bodySmall)
            }
        }
    }
}

@Composable
private fun CheckRow(
    item: Item,
    onToggle: () -> Unit,
    onEdit: () -> Unit,
    itemModifier: Modifier,
    gesture: Modifier,
) {
    val bg = if (item.done) MaterialTheme.colorScheme.surfaceVariant else MaterialTheme.colorScheme.surfaceContainer
    Surface(color = bg, shape = RoundedCornerShape(16.dp), modifier = itemModifier.fillMaxWidth()) {
        Row(
            Modifier.heightIn(min = 56.dp).clickable(onClick = onToggle).then(gesture)
                .padding(start = 4.dp, end = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Checkbox(checked = item.done, onCheckedChange = { onToggle() })
            Text(
                item.text,
                modifier = Modifier.weight(1f),
                style = MaterialTheme.typography.bodyLarge,
                color = if (item.done) MaterialTheme.colorScheme.onSurfaceVariant else MaterialTheme.colorScheme.onSurface,
                textDecoration = if (item.done) TextDecoration.LineThrough else null,
            )
            if (item.done && item.doneByName != null) {
                Text(item.doneByName, style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            IconBtn(R.drawable.ic_edit, stringResource(R.string.edit_item), onEdit)
        }
    }
}

@Composable
private fun AddBar(state: AppState, listId: String, enabled: Boolean) {
    val scope = rememberCoroutineScope()
    var text by rememberSaveable(listId) { mutableStateOf("") }
    var note by rememberSaveable(listId) { mutableStateOf(false) }
    var sending by remember { mutableStateOf(false) }
    Surface(tonalElevation = 3.dp, color = MaterialTheme.colorScheme.surfaceContainer) {
        Column(
            Modifier.navigationBarsPadding().imePadding().padding(horizontal = 16.dp, vertical = 10.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                FilterChip(!note, { note = false }, { ChipLabel(stringResource(R.string.kind_check)) },
                    leadingIcon = { Icon(painterResource(R.drawable.ic_check), null, Modifier.size(16.dp)) })
                FilterChip(note, { note = true }, { ChipLabel(stringResource(R.string.kind_note)) },
                    leadingIcon = { Icon(painterResource(R.drawable.ic_note), null, Modifier.size(16.dp)) })
            }
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                OutlinedTextField(
                    value = text,
                    onValueChange = { text = it },
                    placeholder = { Text(stringResource(if (note) R.string.add_note_hint else R.string.add_item_hint)) },
                    singleLine = !note,
                    maxLines = if (note) 4 else 1,
                    modifier = Modifier.weight(1f),
                )
                FilledIconButton(
                    onClick = {
                        val t = text.trim()
                        if (t.isNotEmpty()) {
                            sending = true
                            scope.launch {
                                if (state.addItem(listId, if (note) "note" else "check", t)) text = ""
                                sending = false
                            }
                        }
                    },
                    enabled = enabled && !sending && text.isNotBlank(),
                    modifier = Modifier.size(52.dp),
                ) {
                    Icon(painterResource(R.drawable.ic_add), stringResource(R.string.add))
                }
            }
        }
    }
}

@Composable
private fun EditItemDialog(item: Item, initial: String, onSave: (String) -> Unit, onDelete: () -> Unit, onDismiss: () -> Unit) {
    var text by remember(item.id, initial) { mutableStateOf(initial) }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(R.string.edit_item)) },
        text = {
            OutlinedTextField(
                value = text, onValueChange = { text = it },
                singleLine = !item.isNote, maxLines = if (item.isNote) 6 else 1,
                modifier = Modifier.fillMaxWidth(),
            )
        },
        confirmButton = {
            TextButton(onClick = { onSave(text) }, enabled = text.isNotBlank()) { Text(stringResource(R.string.save)) }
        },
        dismissButton = {
            Row {
                TextButton(onClick = onDelete) {
                    Text(stringResource(R.string.delete), color = MaterialTheme.colorScheme.error)
                }
                TextButton(onClick = onDismiss) { Text(stringResource(R.string.cancel)) }
            }
        },
    )
}

/**
 * The item changed while the user was editing it and nothing was saved:
 * both versions are shown and the user decides (the draft is kept).
 */
@Composable
private fun TextConflictDialog(
    mine: String,
    current: String,
    onKeepCurrent: () -> Unit,
    onEditMine: () -> Unit,
    onSaveMine: () -> Unit,
) {
    AlertDialog(
        onDismissRequest = onKeepCurrent,
        title = { Text(stringResource(R.string.conflict_title)) },
        text = {
            Column(Modifier.heightIn(max = 420.dp).verticalScroll(rememberScrollState())) {
                Text(stringResource(R.string.conflict_text), style = MaterialTheme.typography.bodyMedium)
                Spacer(Modifier.size(12.dp))
                Text(stringResource(R.string.conflict_current), style = MaterialTheme.typography.labelLarge)
                Text(current, style = MaterialTheme.typography.bodyMedium)
                Spacer(Modifier.size(12.dp))
                Text(stringResource(R.string.conflict_mine), style = MaterialTheme.typography.labelLarge)
                Text(mine, style = MaterialTheme.typography.bodyMedium)
            }
        },
        confirmButton = {
            TextButton(onClick = onSaveMine) { Text(stringResource(R.string.conflict_save_mine)) }
        },
        dismissButton = {
            Row {
                TextButton(onClick = onEditMine) { Text(stringResource(R.string.conflict_edit_mine)) }
                TextButton(onClick = onKeepCurrent) { Text(stringResource(R.string.conflict_keep)) }
            }
        },
    )
}
