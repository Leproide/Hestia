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

import android.graphics.Bitmap
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.ui.draw.rotate
import android.net.Uri
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.platform.LocalContext
import io.github.leproide.hestia.data.AvatarImage
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.annotation.DrawableRes
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.leproide.hestia.R
import io.github.leproide.hestia.data.PublicUser
import io.github.leproide.hestia.ui.theme.listColor
import io.github.leproide.hestia.ui.theme.userColor

@Composable
fun IconBtn(@DrawableRes icon: Int, label: String, onClick: () -> Unit, enabled: Boolean = true) {
    IconButton(onClick = onClick, enabled = enabled) {
        Icon(painterResource(icon), contentDescription = label)
    }
}

@Composable
fun Avatar(user: PublicUser, size: Dp = 36.dp, ring: Color? = null) {
    val state = LocalAppState.current
    if (state != null && user.avatarVersion > 0) {
        LaunchedEffect(user.id, user.avatarVersion) { state.loadAvatar(user.id, user.avatarVersion) }
    }
    val photo = state?.avatarFor(user.id, user.avatarVersion)
    val m = Modifier.size(size).let { if (ring != null) it.border(2.dp, ring, CircleShape) else it }
    if (photo != null) {
        Image(
            bitmap = photo,
            contentDescription = user.displayName,
            contentScale = ContentScale.Crop,
            modifier = m.clip(CircleShape),
        )
        return
    }
    Box(m.background(userColor(user.color, user.id), CircleShape), contentAlignment = Alignment.Center) {
        Text(
            user.displayName.trim().take(1).uppercase().ifEmpty { "?" },
            color = Color.White,
            fontWeight = FontWeight.SemiBold,
            fontSize = (size.value * 0.4f).sp,
            maxLines = 1,
        )
    }
}

/** Overlapping avatars of the people who can see a list. */
@Composable
fun AvatarStack(people: List<PublicUser>, size: Dp = 22.dp, max: Int = 4) {
    val ring = MaterialTheme.colorScheme.surfaceContainer
    Row {
        people.take(max).forEachIndexed { i, p ->
            Box(Modifier.offset(x = (-6 * i).dp)) { Avatar(p, size, ring) }
        }
    }
}

/** Coloured square with the list initial. */
@Composable
fun ListBadge(name: String, color: String, size: Dp = 46.dp) {
    Box(
        Modifier.size(size).background(listColor(color), RoundedCornerShape(14.dp)),
        contentAlignment = Alignment.Center,
    ) {
        Text(name.trim().take(1).uppercase(), color = Color.White, fontWeight = FontWeight.Bold, fontSize = 18.sp)
    }
}

/**
 * Row of colour swatches that always fits the width (each swatch takes an
 * equal share), so the last one is never cut off on narrow screens.
 */
@Composable
fun ColorPicker(
    keys: List<String>,
    selected: String?,
    colorOf: (String) -> Color,
    labelOf: @Composable (String) -> String,
    onSelect: (String) -> Unit,
    enabled: Boolean = true,
    circle: Boolean = false,
) {
    val ringColor = MaterialTheme.colorScheme.onSurface
    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        keys.forEach { key ->
            val sel = key == selected
            val shape = if (circle) CircleShape else RoundedCornerShape(12.dp)
            val label = labelOf(key)
            Box(
                Modifier
                    .weight(1f)
                    .aspectRatio(1f)
                    .border(3.dp, if (sel) ringColor else Color.Transparent, shape)
                    .padding(4.dp)
                    .background(colorOf(key), shape)
                    .selectable(selected = sel, enabled = enabled, role = Role.RadioButton) { onSelect(key) }
                    .semantics { contentDescription = label },
                contentAlignment = Alignment.Center,
            ) {
                if (sel) {
                    Icon(painterResource(R.drawable.ic_check), null, tint = Color.White, modifier = Modifier.size(18.dp))
                }
            }
        }
    }
}

/** Refresh icon that spins while [refreshing] is true. */
@Composable
fun RefreshButton(refreshing: Boolean, onClick: () -> Unit) {
    val transition = rememberInfiniteTransition(label = "refresh")
    val angle by transition.animateFloat(
        initialValue = 0f,
        targetValue = 360f,
        animationSpec = infiniteRepeatable(tween(durationMillis = 800, easing = LinearEasing)),
        label = "angle",
    )
    IconButton(onClick = onClick, enabled = !refreshing) {
        Icon(
            painterResource(R.drawable.ic_refresh),
            contentDescription = stringResource(R.string.refresh),
            modifier = if (refreshing) Modifier.rotate(angle) else Modifier,
        )
    }
}

/** Chips that scroll horizontally instead of wrapping their labels. */
@Composable
fun ChipRow(content: @Composable () -> Unit) {
    Row(
        Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) { content() }
}

/** Single-line chip label (never wraps). */
@Composable
fun ChipLabel(text: String) {
    Text(text, maxLines = 1, softWrap = false)
}

/** String resource for a colour key (lists and users share the names). */
fun colorLabelRes(key: String): Int = when (key) {
    "orange" -> R.string.color_orange
    "yellow" -> R.string.color_yellow
    "green" -> R.string.color_green
    "purple" -> R.string.color_purple
    "red" -> R.string.color_red
    "teal" -> R.string.color_teal
    "gray" -> R.string.color_gray
    "pink" -> R.string.color_pink
    "brown" -> R.string.color_brown
    "slate" -> R.string.color_slate
    "amber" -> R.string.color_amber
    else -> R.string.color_blue
}

/**
 * Big avatar with "add/change photo" and "remove photo". Uses the system
 * photo picker: no storage permission is needed.
 */
@Composable
fun PhotoEditor(user: PublicUser, enabled: Boolean, onCropped: (ByteArray) -> Unit, onRemove: () -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val state = LocalAppState.current
    var toCrop by remember { mutableStateOf<Bitmap?>(null) }
    val picker = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri: Uri? ->
        if (uri != null) {
            scope.launch {
                try {
                    toCrop = withContext(Dispatchers.IO) { AvatarImage.decodeForCrop(context, uri) }
                } catch (e: CancellationException) {
                    throw e
                } catch (_: Exception) {
                    state?.message = UiMessage(R.string.err_invalid_image)
                }
            }
        }
    }
    toCrop?.let { bmp ->
        AvatarCropDialog(
            bitmap = bmp,
            onConfirm = { jpeg -> toCrop = null; onCropped(jpeg) },
            onDismiss = { toCrop = null },
        )
    }
    Row(verticalAlignment = Alignment.CenterVertically) {
        Avatar(user, 64.dp)
        Spacer(Modifier.width(16.dp))
        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
            TextButton(
                onClick = { picker.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly)) },
                enabled = enabled,
            ) {
                Text(
                    stringResource(if (user.avatarVersion > 0) R.string.change_photo else R.string.add_photo),
                    maxLines = 1,
                )
            }
            if (user.avatarVersion > 0) {
                TextButton(onClick = onRemove, enabled = enabled) {
                    Text(stringResource(R.string.remove_photo), color = MaterialTheme.colorScheme.error, maxLines = 1)
                }
            }
        }
    }
}

@Composable
fun PasswordField(
    value: String,
    onChange: (String) -> Unit,
    label: String,
    modifier: Modifier = Modifier,
    placeholder: String? = null,
) {
    var visible by remember { mutableStateOf(false) }
    OutlinedTextField(
        value = value,
        onValueChange = onChange,
        label = { Text(label) },
        placeholder = if (placeholder != null) {
            { Text(placeholder) }
        } else {
            null
        },
        singleLine = true,
        visualTransformation = if (visible) VisualTransformation.None else PasswordVisualTransformation(),
        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password, autoCorrectEnabled = false),
        trailingIcon = {
            IconBtn(
                R.drawable.ic_eye,
                stringResource(if (visible) R.string.hide_password else R.string.show_password),
                { visible = !visible },
            )
        },
        modifier = modifier,
    )
}

@Composable
fun ConfirmDialog(
    text: String,
    confirmLabel: String,
    onConfirm: () -> Unit,
    onDismiss: () -> Unit,
) {
    AlertDialog(
        onDismissRequest = onDismiss,
        text = { Text(text) },
        confirmButton = {
            TextButton(onClick = onConfirm) {
                Text(confirmLabel, color = MaterialTheme.colorScheme.error)
            }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.cancel)) } },
    )
}
