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

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.ImageDecoder
import android.net.Uri
import android.os.Build
import java.io.ByteArrayOutputStream
import java.io.IOException
import kotlin.math.max
import kotlin.math.min

/**
 * Avatar image helpers: decode a picked photo at a size good for the crop
 * screen, then cut the chosen circle area into a small square JPEG.
 * The server re-encodes it again (and strips metadata).
 */
object AvatarImage {
    /** Side of the uploaded square, in pixels. */
    const val SIDE = 256
    /** Longest side of the bitmap shown in the crop screen. */
    private const val PREVIEW_MAX = 1600
    private const val MAX_INPUT_BYTES = 30L * 1024 * 1024

    /** Blocking: call from Dispatchers.IO. EXIF rotation applied on API 28+. */
    fun decodeForCrop(context: Context, uri: Uri): Bitmap {
        val resolver = context.contentResolver
        resolver.openAssetFileDescriptor(uri, "r")?.use {
            if (it.length > MAX_INPUT_BYTES) throw IOException("image too large")
        }
        if (Build.VERSION.SDK_INT >= 28) {
            val source = ImageDecoder.createSource(resolver, uri)
            return ImageDecoder.decodeBitmap(source) { decoder, info, _ ->
                val w = info.size.width
                val h = info.size.height
                val f = max(1, (max(w, h) + PREVIEW_MAX - 1) / PREVIEW_MAX)
                decoder.setTargetSize(max(1, w / f), max(1, h / f))
                decoder.allocator = ImageDecoder.ALLOCATOR_SOFTWARE
            }
        }
        // API 26-27: sample down while decoding (EXIF rotation not applied).
        val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        resolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it, null, bounds) }
        var sample = 1
        while (max(bounds.outWidth, bounds.outHeight) / sample > PREVIEW_MAX * 2) sample *= 2
        val opts = BitmapFactory.Options().apply { inSampleSize = sample }
        return resolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it, null, opts) }
            ?: throw IOException("cannot decode image")
    }

    /**
     * Cuts the square (left, top, side) — in bitmap pixels — and returns it as
     * a SIDE x SIDE JPEG. Blocking: call from Dispatchers.IO.
     */
    fun cropToJpeg(src: Bitmap, left: Int, top: Int, side: Int): ByteArray {
        val l = left.coerceIn(0, src.width - 1)
        val t = top.coerceIn(0, src.height - 1)
        val s = side.coerceAtMost(min(src.width - l, src.height - t)).coerceAtLeast(1)
        val square = Bitmap.createBitmap(src, l, t, s, s)
        val scaled = Bitmap.createScaledBitmap(square, SIDE, SIDE, true)
        val out = ByteArrayOutputStream()
        scaled.compress(Bitmap.CompressFormat.JPEG, 90, out)
        if (scaled !== square && scaled !== src) scaled.recycle()
        if (square !== src) square.recycle()
        return out.toByteArray()
    }
}
