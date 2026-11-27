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

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.Checkbox
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import io.github.leproide.hestia.R
import io.github.leproide.hestia.data.LIST_COLORS
import io.github.leproide.hestia.data.PublicUser
import io.github.leproide.hestia.ui.AppState
import io.github.leproide.hestia.ui.Avatar
import io.github.leproide.hestia.ui.ConfirmDialog
import io.github.leproide.hestia.ui.IconBtn
import io.github.leproide.hestia.ui.ColorPicker
import io.github.leproide.hestia.ui.colorLabelRes
import io.github.leproide.hestia.ui.theme.listColor
import kotlinx.coroutines.launch

@Composable
fun ListEditorScreen(state: AppState, id: String?) {
    val scope = rememberCoroutineScope()
    val me = state.me ?: return
    val existing = state.detail?.takeIf { id != null && it.summary.id == id }?.summary
    val isOwner = id == null || existing?.canManage == true
    val canShare = me.canShare || me.isAdmin

    var name by rememberSaveable(id) { mutableStateOf(existing?.name ?: "") }
    var color by rememberSaveable(id) { mutableStateOf(existing?.color ?: "blue") }
    val selected = remember(id) { mutableStateListOf<String>().apply { existing?.visibleTo?.forEach { add(it.id) } } }
    var query by rememberSaveable { mutableStateOf("") }
    var confirmDelete by remember { mutableStateOf(false) }

    LaunchedEffect(Unit) { state.loadDirectory() }

    // Candidates: directory (active users) plus anyone already selected.
    val candidates: List<PublicUser> = remember(state.directory, existing) {
        val map = LinkedHashMap<String, PublicUser>()
        state.directory.forEach { map[it.id] = it }
        existing?.visibleTo?.forEach { map.putIfAbsent(it.id, it) }
        map.values.filter { it.id != me.id && it.id != existing?.owner?.id }
    }
    val shown = candidates.filter {
        query.isBlank() || it.displayName.contains(query, true) || it.username.contains(query, true)
    }

    Scaffold(
        topBar = {
            TopAppBar(
                title = { Text(stringResource(if (id == null) R.string.new_list else R.string.edit_list)) },
                navigationIcon = { IconBtn(R.drawable.ic_close, stringResource(R.string.close), { state.back() }) },
                actions = {
                    if (isOwner) {
                        Button(
                            onClick = {
                                scope.launch { state.saveList(id, name.trim(), color, selected.toList()) }
                            },
                            enabled = !state.busy && name.isNotBlank(),
                            modifier = Modifier.padding(end = 8.dp),
                        ) { Text(stringResource(R.string.save)) }
                    }
                },
            )
        },
    ) { pad ->
        Column(
            Modifier.padding(pad).imePadding().verticalScroll(rememberScrollState()).padding(20.dp),
            verticalArrangement = Arrangement.spacedBy(22.dp),
        ) {
            if (!isOwner) {
                Text(stringResource(R.string.not_owner_hint), color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            OutlinedTextField(
                value = name, onValueChange = { if (it.length <= 80) name = it },
                label = { Text(stringResource(R.string.name)) },
                singleLine = true, enabled = isOwner,
                modifier = Modifier.fillMaxWidth(),
            )

            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text(stringResource(R.string.color), style = MaterialTheme.typography.titleSmall)
                ColorPicker(
                    keys = LIST_COLORS,
                    selected = color,
                    colorOf = { listColor(it) },
                    labelOf = { stringResource(colorLabelRes(it)) },
                    onSelect = { color = it },
                    enabled = isOwner,
                )
            }

            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Row(verticalAlignment = Alignment.Bottom) {
                    Column(Modifier.weight(1f)) {
                        Text(stringResource(R.string.visible_to), style = MaterialTheme.typography.titleSmall)
                        Text(stringResource(R.string.visible_to_hint), style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    if (isOwner && canShare && candidates.isNotEmpty()) {
                        TextButton(onClick = {
                            selected.clear(); selected.addAll(candidates.map { it.id })
                        }) { Text(stringResource(R.string.select_all)) }
                    }
                }
                if (!canShare) {
                    Text(stringResource(R.string.share_disabled), style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                if (candidates.size > 6) {
                    OutlinedTextField(
                        value = query, onValueChange = { query = it },
                        placeholder = { Text(stringResource(R.string.search_user)) },
                        singleLine = true, modifier = Modifier.fillMaxWidth(),
                    )
                }
                Surface(color = MaterialTheme.colorScheme.surfaceContainer, shape = RoundedCornerShape(18.dp)) {
                    Column {
                        val owner = existing?.owner ?: me.toPublic()
                        PersonRow(owner, if (owner.id == me.id) stringResource(R.string.you_owner, owner.displayName)
                            else owner.displayName, stringResource(R.string.owner)) {
                            Icon(painterResource(R.drawable.ic_lock), stringResource(R.string.owner),
                                tint = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(end = 12.dp))
                        }
                        shown.forEach { u ->
                            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                            val checked = u.id in selected
                            // Without share permission a user may only remove people.
                            val canToggle = isOwner && (canShare || checked)
                            PersonRow(u, u.displayName, "@" + u.username) {
                                Checkbox(
                                    checked = checked, enabled = canToggle,
                                    onCheckedChange = { on -> if (on) selected.add(u.id) else selected.remove(u.id) },
                                )
                            }
                        }
                    }
                }
                if (canShare) {
                    Text(stringResource(R.string.users_from_server), style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }

            if (id != null && existing?.canDelete == true) {
                Spacer(Modifier.height(8.dp))
                OutlinedButton(
                    onClick = { confirmDelete = true },
                    modifier = Modifier.fillMaxWidth().height(48.dp),
                ) { Text(stringResource(R.string.delete_list), color = MaterialTheme.colorScheme.error) }
            }
        }
    }

    if (confirmDelete && id != null) {
        ConfirmDialog(
            text = stringResource(R.string.delete_list_confirm, name),
            confirmLabel = stringResource(R.string.delete),
            onConfirm = { confirmDelete = false; scope.launch { state.deleteList(id) } },
            onDismiss = { confirmDelete = false },
        )
    }
}

@Composable
private fun PersonRow(u: PublicUser, title: String, subtitle: String, trailing: @Composable () -> Unit) {
    Row(
        Modifier.fillMaxWidth().heightIn(min = 60.dp).padding(start = 16.dp, end = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Avatar(u)
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Text(title, style = MaterialTheme.typography.titleSmall)
            Text(subtitle, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        trailing()
    }
}
