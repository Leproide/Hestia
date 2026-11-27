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

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExtendedFloatingActionButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import io.github.leproide.hestia.R
import io.github.leproide.hestia.data.ListSummary
import io.github.leproide.hestia.ui.AppState
import io.github.leproide.hestia.ui.AvatarStack
import io.github.leproide.hestia.ui.IconBtn
import io.github.leproide.hestia.ui.ListBadge
import io.github.leproide.hestia.ui.Screen
import io.github.leproide.hestia.ui.ChipLabel
import io.github.leproide.hestia.ui.RefreshButton
import io.github.leproide.hestia.ui.ReorderState
import io.github.leproide.hestia.ui.reorderGesture
import io.github.leproide.hestia.ui.reorderVisual
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.IconButton
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import io.github.leproide.hestia.ui.ChipRow
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

private enum class Filter { ALL, MINE, SHARED }

/** Bottom navigation shared by the top-level screens. */
@Composable
fun MainNavBar(state: AppState, current: Screen) {
    val isAdmin = state.me?.isAdmin == true
    NavigationBar {
        NavigationBarItem(
            selected = current == Screen.Lists,
            onClick = { if (current != Screen.Lists) state.switchTop(Screen.Lists) },
            icon = { Icon(painterResource(R.drawable.ic_lists), null) },
            label = { Text(stringResource(R.string.my_lists), maxLines = 1) },
        )
        if (isAdmin) {
            NavigationBarItem(
                selected = current == Screen.Users,
                onClick = { if (current != Screen.Users) state.switchTop(Screen.Users) },
                icon = { Icon(painterResource(R.drawable.ic_users), null) },
                label = { Text(stringResource(R.string.users), maxLines = 1) },
            )
        }
        NavigationBarItem(
            selected = current == Screen.Settings,
            onClick = { if (current != Screen.Settings) state.switchTop(Screen.Settings) },
            icon = { Icon(painterResource(R.drawable.ic_settings), null) },
            label = { Text(stringResource(R.string.settings), maxLines = 1) },
        )
    }
}

@Composable
fun ListsScreen(state: AppState) {
    val scope = rememberCoroutineScope()
    var query by rememberSaveable { mutableStateOf("") }
    var filter by rememberSaveable { mutableStateOf(Filter.ALL) }
    val me = state.me

    // Live updates come from AppState.syncLoop; this slow poll is only a
    // safety net (and loads the lists when the screen opens).
    LaunchedEffect(state.foreground) {
        if (!state.foreground) return@LaunchedEffect
        while (true) {
            state.refreshLists()
            delay(60_000)
        }
    }

    val listState = rememberLazyListState()
    val reorder = remember { ReorderState(listState) }
    val haptic = LocalHapticFeedback.current
    val onDragStart = { haptic.performHapticFeedback(HapticFeedbackType.LongPress) }
    // Reordering makes sense only on the full, unfiltered list.
    val canReorder = filter == Filter.ALL && query.isBlank()
    val byId = state.lists.associateBy { it.id }
    SideEffect {
        reorder.currentIds = state.lists.map { it.id }
        reorder.groupOf = { k -> byId[k]?.let { if (it.favorite) 0 else 1 } ?: -1 }
    }
    val shown = state.lists.filter { l ->
        val f = when (filter) {
            Filter.ALL -> true
            Filter.MINE -> l.owner.id == me?.id
            Filter.SHARED -> l.owner.id != me?.id
        }
        f && (query.isBlank() || l.name.contains(query.trim(), ignoreCase = true))
    }

    // While dragging, show the working order.
    val displayed = if (reorder.draggingKey != null) {
        reorder.order.mapNotNull { byId[it] } + shown.filter { it.id !in reorder.order }
    } else {
        shown
    }

    Scaffold(
        topBar = {
            TopAppBar(
                title = {
                    Column {
                        if (me != null) {
                            Text(stringResource(R.string.greeting, me.displayName),
                                style = MaterialTheme.typography.bodyMedium,
                                color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                        Text(stringResource(R.string.my_lists), style = MaterialTheme.typography.headlineMedium)
                    }
                },
                actions = {
                    RefreshButton(state.listsRefreshing) { scope.launch { state.userRefreshLists() } }
                },
            )
        },
        bottomBar = { MainNavBar(state, Screen.Lists) },
        floatingActionButton = {
            if (me?.canCreate == true || me?.isAdmin == true) {
                ExtendedFloatingActionButton(
                    onClick = { state.navigate(Screen.ListEditor(null)) },
                    containerColor = MaterialTheme.colorScheme.primary,
                    contentColor = MaterialTheme.colorScheme.onPrimary,
                    icon = { Icon(painterResource(R.drawable.ic_add), null) },
                    text = { Text(stringResource(R.string.new_list)) },
                )
            }
        },
    ) { pad ->
        PullToRefreshBox(
            isRefreshing = state.listsRefreshing,
            onRefresh = { scope.launch { state.userRefreshLists() } },
            modifier = Modifier.fillMaxSize().padding(pad),
        ) {
        LazyColumn(
            Modifier.fillMaxSize(),
            state = listState,
            contentPadding = PaddingValues(start = 20.dp, end = 20.dp, top = 4.dp, bottom = 96.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            item {
                OutlinedTextField(
                    value = query, onValueChange = { query = it },
                    placeholder = { Text(stringResource(R.string.search_lists)) },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
            }
            item {
                ChipRow {
                    FilterChip(filter == Filter.ALL, { filter = Filter.ALL },
                        { ChipLabel(stringResource(R.string.filter_all, state.lists.size)) })
                    FilterChip(filter == Filter.MINE, { filter = Filter.MINE },
                        { ChipLabel(stringResource(R.string.filter_mine)) })
                    FilterChip(filter == Filter.SHARED, { filter = Filter.SHARED },
                        { ChipLabel(stringResource(R.string.filter_shared)) })
                }
            }
            if (shown.isEmpty()) {
                item {
                    Text(stringResource(R.string.no_lists), color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(vertical = 24.dp))
                }
            }
            items(displayed, key = { it.id }) { l ->
                ListCard(
                    l, me?.id,
                    onClick = { state.openList(l.id) },
                    onStar = { scope.launch { state.toggleFavorite(l.id) } },
                    itemModifier = reorderVisual(reorder, l.id, 18.dp),
                    gesture = if (canReorder) {
                        Modifier.reorderGesture(reorder, l.id, onDragStart) { ids ->
                            scope.launch { state.reorderLists(ids) }
                        }
                    } else {
                        Modifier
                    },
                )
            }
        }
        }
    }
}

@Composable
private fun ListCard(
    l: ListSummary,
    myId: String?,
    onClick: () -> Unit,
    onStar: () -> Unit,
    itemModifier: Modifier,
    gesture: Modifier,
) {
    val res = LocalContext.current.resources
    val people = listOf(l.owner) + l.visibleTo
    val meta = when {
        l.visibleTo.isEmpty() && l.owner.id == myId -> stringResource(R.string.only_me)
        l.owner.id != myId -> stringResource(R.string.from_user, l.owner.displayName)
        else -> res.getQuantityString(R.plurals.shared_with, l.visibleTo.size, l.visibleTo.size)
    }
    Card(
        onClick = onClick,
        shape = RoundedCornerShape(18.dp),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainer),
        modifier = itemModifier.fillMaxWidth(),
    ) {
        Row(
            Modifier.fillMaxWidth().then(gesture).padding(start = 16.dp, top = 16.dp, bottom = 16.dp, end = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            ListBadge(l.name, l.color)
            Spacer(Modifier.width(14.dp))
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Row {
                    Text(l.name, style = MaterialTheme.typography.titleMedium, maxLines = 1,
                        overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f))
                    if (l.total > 0) {
                        Text(stringResource(R.string.progress, l.done, l.total),
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
                LinearProgressIndicator(
                    progress = { if (l.total == 0) 0f else l.done.toFloat() / l.total },
                    modifier = Modifier.fillMaxWidth().height(5.dp),
                )
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(meta, style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.weight(1f))
                    AvatarStack(people)
                }
            }
            IconButton(onClick = onStar) {
                Icon(
                    painterResource(if (l.favorite) R.drawable.ic_star_filled else R.drawable.ic_star),
                    contentDescription = stringResource(if (l.favorite) R.string.favorite_remove else R.string.favorite_add),
                    tint = if (l.favorite) Color(0xFFF59F00) else MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
    }
}
