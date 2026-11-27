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

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.os.Build
import android.os.PersistableBundle
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.Checkbox
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.dp
import io.github.leproide.hestia.R
import io.github.leproide.hestia.data.User
import io.github.leproide.hestia.data.UserEdit
import io.github.leproide.hestia.ui.AppState
import io.github.leproide.hestia.ui.Avatar
import io.github.leproide.hestia.ui.ChipLabel
import io.github.leproide.hestia.ui.ChipRow
import io.github.leproide.hestia.ui.ColorPicker
import io.github.leproide.hestia.ui.PhotoEditor
import io.github.leproide.hestia.ui.colorLabelRes
import io.github.leproide.hestia.ui.theme.USER_COLOR_VALUES
import androidx.compose.ui.graphics.Color
import io.github.leproide.hestia.ui.ConfirmDialog
import io.github.leproide.hestia.ui.IconBtn
import io.github.leproide.hestia.ui.PasswordField
import io.github.leproide.hestia.ui.Screen
import kotlinx.coroutines.launch
import java.security.SecureRandom

@Composable
fun UsersScreen(state: AppState) {
    LaunchedEffect(Unit) { state.refreshUsers() }
    val users = state.users
    Scaffold(
        topBar = {
            TopAppBar(
                title = { Text(stringResource(R.string.users), style = MaterialTheme.typography.headlineMedium) },
                actions = {
                    IconBtn(R.drawable.ic_user_add, stringResource(R.string.new_user),
                        { state.navigate(Screen.UserEditor(null)) })
                },
            )
        },
        bottomBar = { MainNavBar(state, Screen.Users) },
    ) { pad ->
        LazyColumn(
            Modifier.fillMaxSize().padding(pad),
            contentPadding = PaddingValues(horizontal = 20.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            item {
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    Stat(users.size, stringResource(R.string.users), Modifier.weight(1f))
                    Stat(users.count { it.isAdmin }, stringResource(R.string.admins), Modifier.weight(1f))
                    Stat(users.count { !it.active }, stringResource(R.string.disabled_count), Modifier.weight(1f))
                }
            }
            items(users, key = { it.id }) { u -> UserCard(u) { state.navigate(Screen.UserEditor(u.id)) } }
        }
    }
}

@Composable
private fun Stat(n: Int, label: String, modifier: Modifier) {
    Surface(color = MaterialTheme.colorScheme.surfaceContainer, shape = RoundedCornerShape(14.dp), modifier = modifier) {
        Column(Modifier.padding(12.dp)) {
            Text(n.toString(), style = MaterialTheme.typography.titleLarge)
            Text(label, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

@Composable
private fun UserCard(u: User, onClick: () -> Unit) {
    val role = when {
        !u.active -> stringResource(R.string.role_disabled)
        u.isAdmin -> stringResource(R.string.role_admin)
        else -> stringResource(R.string.role_user)
    }
    val perm = when {
        u.isAdmin -> stringResource(R.string.perm_all)
        u.canCreate && u.canShare -> stringResource(R.string.perm_create_share)
        u.canCreate -> stringResource(R.string.perm_create_only)
        else -> stringResource(R.string.perm_use_only)
    }
    Card(
        onClick = onClick,
        shape = RoundedCornerShape(18.dp),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainer),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Row(Modifier.padding(14.dp), verticalAlignment = Alignment.CenterVertically) {
            Avatar(u.toPublic(), 44.dp)
            Spacer(Modifier.width(14.dp))
            Column(Modifier.weight(1f)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(u.displayName, style = MaterialTheme.typography.titleMedium)
                    Spacer(Modifier.width(8.dp))
                    Surface(
                        color = if (u.isAdmin && u.active) MaterialTheme.colorScheme.onSurface
                        else MaterialTheme.colorScheme.primaryContainer,
                        shape = RoundedCornerShape(50),
                    ) {
                        Text(
                            role, style = MaterialTheme.typography.labelSmall,
                            color = if (u.isAdmin && u.active) MaterialTheme.colorScheme.surface
                            else MaterialTheme.colorScheme.onPrimaryContainer,
                            modifier = Modifier.padding(horizontal = 8.dp, vertical = 2.dp),
                        )
                    }
                }
                Text("@${u.username} · $perm", style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
    }
}

/** Random temporary password (16 chars, unambiguous alphabet). */
private fun randomPassword(): String {
    val alphabet = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
    val rnd = SecureRandom()
    return String(CharArray(16) { alphabet[rnd.nextInt(alphabet.length)] })
}

@Composable
fun UserEditorScreen(state: AppState, id: String?) {
    val scope = rememberCoroutineScope()
    val original = state.users.firstOrNull { it.id == id }
    val isSelf = id != null && id == state.me?.id

    // rememberSaveable cannot store data classes without a Saver: keep the
    // form in remember (it is short-lived) and the password out of saved state.
    var form by remember(id) { mutableStateOf(original?.let { UserEdit.of(it) } ?: UserEdit()) }
    var password by remember(id) { mutableStateOf("") }
    var shownPassword by remember { mutableStateOf<String?>(null) }
    // Password generated in this editor session: shown once after saving.
    var lastGenerated by remember(id) { mutableStateOf<String?>(null) }
    var confirmDelete by remember { mutableStateOf(false) }

    Scaffold(
        topBar = {
            TopAppBar(
                title = { Text(stringResource(if (id == null) R.string.new_user else R.string.edit_user)) },
                navigationIcon = { IconBtn(R.drawable.ic_back, stringResource(R.string.back), { state.back() }) },
                actions = {
                    Button(
                        onClick = {
                            scope.launch {
                                val sent = password
                                val saved = state.saveUser(id, form.copy(password = sent.ifEmpty { null }))
                                if (saved != null) {
                                    password = ""
                                    if (sent.isNotEmpty() && sent == lastGenerated) {
                                        shownPassword = sent
                                    } else {
                                        state.back()
                                    }
                                }
                            }
                        },
                        enabled = !state.busy && form.username.isNotBlank() &&
                            (id != null || password.length >= 10) && (password.isEmpty() || password.length >= 10),
                        modifier = Modifier.padding(end = 8.dp),
                    ) { Text(stringResource(R.string.save)) }
                },
            )
        },
    ) { pad ->
        Column(
            Modifier.padding(pad).imePadding().verticalScroll(rememberScrollState()).padding(20.dp),
            verticalArrangement = Arrangement.spacedBy(18.dp),
        ) {
            if (original != null) {
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    PhotoEditor(
                        user = original.toPublic().copy(color = form.color ?: original.color),
                        enabled = !state.busy,
                        onCropped = { jpeg -> scope.launch { state.changeAvatar(original.id, jpeg) } },
                        onRemove = { scope.launch { state.changeAvatar(original.id, null) } },
                    )
                    Text(
                        original.lastLogin?.let { stringResource(R.string.last_login, formatDate(it)) }
                            ?: stringResource(R.string.never_logged),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            } else {
                Text(stringResource(R.string.photo_after_create), style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(stringResource(R.string.avatar_color), style = MaterialTheme.typography.titleSmall)
                ColorPicker(
                    keys = USER_COLOR_VALUES.keys.toList(),
                    selected = form.color,
                    colorOf = { Color(USER_COLOR_VALUES.getValue(it)) },
                    labelOf = { stringResource(colorLabelRes(it)) },
                    onSelect = { form = form.copy(color = it) },
                    circle = true,
                )
            }
            OutlinedTextField(
                value = form.displayName, onValueChange = { if (it.length <= 40) form = form.copy(displayName = it) },
                label = { Text(stringResource(R.string.display_name)) }, singleLine = true,
                modifier = Modifier.fillMaxWidth(),
            )
            OutlinedTextField(
                value = form.username,
                onValueChange = { v -> form = form.copy(username = v.lowercase().filter { it in 'a'..'z' || it in '0'..'9' || it in "._-" }.take(32)) },
                label = { Text(stringResource(R.string.username)) }, singleLine = true,
                modifier = Modifier.fillMaxWidth(),
            )
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    PasswordField(
                        password, { password = it }, stringResource(R.string.new_password), Modifier.weight(1f),
                        placeholder = stringResource(if (id == null) R.string.password_rules else R.string.password_keep),
                    )
                    OutlinedButton(onClick = {
                        val p = randomPassword()
                        lastGenerated = p
                        password = p
                        form = form.copy(mustChangePassword = true)
                    }) { Text(stringResource(R.string.generate), maxLines = 1) }
                }
                CheckLine(stringResource(R.string.must_change), form.mustChangePassword) {
                    form = form.copy(mustChangePassword = it)
                }
            }

            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(stringResource(R.string.role), style = MaterialTheme.typography.titleSmall)
                ChipRow {
                    FilterChip(!form.isAdmin, { form = form.copy(isAdmin = false) }, { ChipLabel(stringResource(R.string.role_user)) })
                    FilterChip(form.isAdmin, { form = form.copy(isAdmin = true) }, { ChipLabel(stringResource(R.string.role_admin)) })
                }
            }

            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(stringResource(R.string.permissions), style = MaterialTheme.typography.titleSmall)
                Surface(color = MaterialTheme.colorScheme.surfaceContainer, shape = RoundedCornerShape(18.dp)) {
                    Column {
                        PermRow(stringResource(R.string.perm_active), stringResource(R.string.perm_active_d),
                            form.active, enabled = !isSelf) { form = form.copy(active = it) }
                        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                        PermRow(stringResource(R.string.perm_create), stringResource(R.string.perm_create_d),
                            form.canCreate) { form = form.copy(canCreate = it) }
                        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                        PermRow(stringResource(R.string.perm_share), stringResource(R.string.perm_share_d),
                            form.canShare) { form = form.copy(canShare = it) }
                        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                        PermRow(stringResource(R.string.perm_delete), stringResource(R.string.perm_delete_d),
                            form.canDeleteOthers) { form = form.copy(canDeleteOthers = it) }
                    }
                }
            }

            if (id != null && !isSelf) {
                OutlinedButton(onClick = { confirmDelete = true }, modifier = Modifier.fillMaxWidth().height(48.dp)) {
                    Text(stringResource(R.string.remove_user), color = MaterialTheme.colorScheme.error)
                }
            }
        }
    }

    if (confirmDelete && id != null) {
        ConfirmDialog(
            text = stringResource(R.string.remove_user_confirm, original?.displayName ?: ""),
            confirmLabel = stringResource(R.string.delete),
            onConfirm = { confirmDelete = false; scope.launch { state.deleteUser(id) } },
            onDismiss = { confirmDelete = false },
        )
    }

    shownPassword?.let { pw ->
        val ctx = LocalContext.current
        AlertDialog(
            onDismissRequest = {},
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    Text(stringResource(R.string.generated_password))
                    SelectionContainer {
                        Text(pw, style = MaterialTheme.typography.titleLarge, fontFamily = FontFamily.Monospace)
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { shownPassword = null; lastGenerated = null; state.back() }) {
                    Text(stringResource(R.string.ok))
                }
            },
            dismissButton = {
                TextButton(onClick = { copySensitive(ctx, pw) }) { Text(stringResource(R.string.copy)) }
            },
        )
    }
}

/** Copies a secret to the clipboard, flagged as sensitive (hidden in previews on Android 13+). */
private fun copySensitive(ctx: Context, text: String) {
    val cm = ctx.getSystemService(ClipboardManager::class.java) ?: return
    val clip = ClipData.newPlainText("password", text)
    if (Build.VERSION.SDK_INT >= 33) {
        clip.description.extras = PersistableBundle().apply { putBoolean("android.content.extra.IS_SENSITIVE", true) }
    }
    cm.setPrimaryClip(clip)
}

private fun formatDate(iso: String): String = try {
    val inst = java.time.OffsetDateTime.parse(iso).toLocalDateTime()
    inst.format(java.time.format.DateTimeFormatter.ofLocalizedDateTime(java.time.format.FormatStyle.SHORT))
} catch (_: Exception) {
    iso
}

@Composable
private fun CheckLine(label: String, checked: Boolean, onChange: (Boolean) -> Unit) {
    Row(
        Modifier.fillMaxWidth().heightIn(min = 44.dp).toggleable(checked, role = Role.Checkbox, onValueChange = onChange),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Checkbox(checked = checked, onCheckedChange = null)
        Spacer(Modifier.width(8.dp))
        Text(label, style = MaterialTheme.typography.bodyMedium)
    }
}

@Composable
private fun PermRow(title: String, desc: String, checked: Boolean, enabled: Boolean = true, onChange: (Boolean) -> Unit) {
    Row(
        Modifier
            .fillMaxWidth()
            .heightIn(min = 64.dp)
            .toggleable(checked, enabled = enabled, role = Role.Switch, onValueChange = onChange)
            .padding(horizontal = 16.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            Text(title, style = MaterialTheme.typography.titleSmall)
            Text(desc, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        Switch(checked = checked, onCheckedChange = null, enabled = enabled)
    }
}
