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
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectTransformGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Button
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Slider
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathFillType
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import io.github.leproide.hestia.R
import io.github.leproide.hestia.data.AvatarImage
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlin.math.min
import kotlin.math.roundToInt

private const val MAX_ZOOM = 6f

/**
 * Full-screen crop editor: drag to move, pinch (or use the slider) to zoom.
 * The circle is the final avatar; the image always covers it entirely.
 * [onConfirm] receives the cropped JPEG.
 */
@Composable
fun AvatarCropDialog(bitmap: Bitmap, onConfirm: (ByteArray) -> Unit, onDismiss: () -> Unit) {
    val image = remember(bitmap) { bitmap.asImageBitmap() }
    val scope = rememberCoroutineScope()
    var viewport by remember { mutableStateOf(IntSize.Zero) }
    var zoom by remember { mutableFloatStateOf(1f) }
    var offset by remember { mutableStateOf(Offset.Zero) }
    var working by remember { mutableStateOf(false) }

    // Geometry derived from the viewport (a square) and the bitmap size.
    val side = viewport.width.toFloat()
    val circle = side * 0.86f
    val base = if (side > 0f) circle / min(bitmap.width, bitmap.height) else 1f

    /** Keeps the image covering the circle at the current zoom. */
    fun clamp(o: Offset, z: Float): Offset {
        val k = base * z
        val maxX = ((bitmap.width * k - circle) / 2f).coerceAtLeast(0f)
        val maxY = ((bitmap.height * k - circle) / 2f).coerceAtLeast(0f)
        return Offset(o.x.coerceIn(-maxX, maxX), o.y.coerceIn(-maxY, maxY))
    }

    Dialog(onDismissRequest = onDismiss, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        Column(
            Modifier.fillMaxSize().background(Color.Black).safeDrawingPadding().padding(16.dp),
            verticalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(
                stringResource(R.string.crop_title),
                color = Color.White,
                style = MaterialTheme.typography.titleLarge,
            )
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                val hint = stringResource(R.string.crop_hint)
                Canvas(
                    Modifier
                        .fillMaxWidth()
                        .aspectRatio(1f)
                        .onSizeChanged { viewport = it }
                        .semantics { contentDescription = hint }
                        // Restart when the size is known: clamp() depends on it.
                        .pointerInput(bitmap, viewport) {
                            detectTransformGestures { centroid, pan, gestureZoom, _ ->
                                val center = Offset(size.width / 2f, size.height / 2f)
                                val newZoom = (zoom * gestureZoom).coerceIn(1f, MAX_ZOOM)
                                val factor = newZoom / zoom
                                // Zoom around the fingers, then apply the drag.
                                val anchor = centroid - center
                                val moved = (offset - anchor) * factor + anchor + pan
                                zoom = newZoom
                                offset = clamp(moved, newZoom)
                            }
                        },
                ) {
                    val k = base * zoom
                    val w = bitmap.width * k
                    val h = bitmap.height * k
                    val left = size.width / 2f + offset.x - w / 2f
                    val top = size.height / 2f + offset.y - h / 2f
                    drawImage(
                        image = image,
                        dstOffset = IntOffset(left.roundToInt(), top.roundToInt()),
                        dstSize = IntSize(w.roundToInt(), h.roundToInt()),
                    )
                    // Darken everything outside the circle.
                    val r = circle / 2f
                    val c = Offset(size.width / 2f, size.height / 2f)
                    val mask = Path().apply {
                        fillType = PathFillType.EvenOdd
                        addRect(Rect(0f, 0f, size.width, size.height))
                        addOval(Rect(c.x - r, c.y - r, c.x + r, c.y + r))
                    }
                    drawPath(mask, Color.Black.copy(alpha = 0.6f))
                    drawCircle(Color.White, radius = r, center = c, style = Stroke(width = 2.dp.toPx()))
                }
                Text(hint, color = Color.White.copy(alpha = 0.8f), style = MaterialTheme.typography.bodySmall)
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Icon(painterResource(R.drawable.ic_zoom_out), null, tint = Color.White, modifier = Modifier.size(20.dp))
                    Slider(
                        value = zoom,
                        onValueChange = { z ->
                            offset = clamp(offset * (z / zoom), z)
                            zoom = z
                        },
                        valueRange = 1f..MAX_ZOOM,
                        modifier = Modifier.weight(1f).padding(horizontal = 8.dp),
                    )
                    Icon(painterResource(R.drawable.ic_zoom_in), null, tint = Color.White, modifier = Modifier.size(20.dp))
                }
            }
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                TextButton(onClick = onDismiss, enabled = !working) {
                    Text(stringResource(R.string.cancel), color = Color.White)
                }
                Button(
                    enabled = !working && side > 0f,
                    onClick = {
                        working = true
                        // Circle -> bitmap coordinates.
                        val k = base * zoom
                        val imgLeft = side / 2f + offset.x - bitmap.width * k / 2f
                        val imgTop = side / 2f + offset.y - bitmap.height * k / 2f
                        val cropLeft = ((side - circle) / 2f - imgLeft) / k
                        val cropTop = ((side - circle) / 2f - imgTop) / k
                        val cropSide = circle / k
                        scope.launch {
                            val jpeg = withContext(Dispatchers.Default) {
                                AvatarImage.cropToJpeg(
                                    bitmap, cropLeft.roundToInt(), cropTop.roundToInt(), cropSide.roundToInt(),
                                )
                            }
                            onConfirm(jpeg)
                        }
                    },
                ) { Text(stringResource(R.string.use_photo), maxLines = 1) }
            }
        }
    }
}
