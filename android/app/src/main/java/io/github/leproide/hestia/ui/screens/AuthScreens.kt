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

import android.os.Build
import androidx.compose.material3.OutlinedButton
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.input.KeyboardCapitalization
import com.google.mlkit.vision.barcode.common.Barcode
import com.google.mlkit.vision.codescanner.GmsBarcodeScannerOptions
import com.google.mlkit.vision.codescanner.GmsBarcodeScanning
import io.github.leproide.hestia.ui.PairLink
import io.github.leproide.hestia.ui.UiMessage
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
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
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import io.github.leproide.hestia.R
import io.github.leproide.hestia.ui.AppState
import io.github.leproide.hestia.ui.IconBtn
import io.github.leproide.hestia.ui.PasswordField
import kotlinx.coroutines.launch

@Composable
fun LoadingScreen() {
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { CircularProgressIndicator() }
}

/**
 * First start (or after unpairing): the app pairs with the server using a
 * one-time code created in the web UI (Settings > Sessions and devices).
 * The code arrives by scanning its QR code or by typing server and code.
 */
@Composable
fun LoginScreen(state: AppState) {
    val scope = rememberCoroutineScope()
    val ctx = LocalContext.current
    val link = state.pendingPair
    val (defUrl, _) = state.loginScreenDefaults()
    var url by rememberSaveable { mutableStateOf(defUrl) }
    // The code is single-use and short-lived: not kept in the saved state.
    var code by remember { mutableStateOf("") }
    var name by rememberSaveable { mutableStateOf("${Build.MANUFACTURER} ${Build.MODEL}".trim().take(40)) }
    var manual by rememberSaveable { mutableStateOf(false) }
    LaunchedEffect(link) {
        if (link != null) {
            url = link.server; code = link.code; manual = true
        }
    }
    val errQr = stringResource(R.string.err_qr)
    val errScanner = stringResource(R.string.err_scanner)

    fun scan() {
        val options = GmsBarcodeScannerOptions.Builder()
            .setBarcodeFormats(Barcode.FORMAT_QR_CODE)
            .enableAutoZoom()
            .build()
        GmsBarcodeScanning.getClient(ctx, options).startScan()
            .addOnSuccessListener { barcode ->
                val p = PairLink.parse(barcode.rawValue)
                if (p == null) {
                    state.message = UiMessage(R.string.err_generic, errQr)
                } else {
                    url = p.server; code = p.code
                    scope.launch { state.pair(p.server, p.code, name) }
                }
            }
            .addOnFailureListener { state.message = UiMessage(R.string.err_generic, errScanner) }
    }

    Column(
        Modifier
            .fillMaxSize()
            .safeDrawingPadding()
            .imePadding()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 28.dp, vertical = 40.dp),
        verticalArrangement = Arrangement.spacedBy(20.dp),
    ) {
        Box(
            Modifier.size(64.dp).background(MaterialTheme.colorScheme.primary, RoundedCornerShape(20.dp)),
            contentAlignment = Alignment.Center,
        ) {
            Icon(painterResource(R.drawable.ic_check), null, tint = MaterialTheme.colorScheme.onPrimary,
                modifier = Modifier.size(32.dp))
        }
        Text(stringResource(R.string.pair_title), style = MaterialTheme.typography.headlineMedium)
        Text(stringResource(R.string.pair_subtitle), color = MaterialTheme.colorScheme.onSurfaceVariant)

        OutlinedTextField(
            value = name, onValueChange = { name = it.take(40) },
            label = { Text(stringResource(R.string.device_name)) },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )
        Button(
            onClick = { scan() },
            enabled = !state.busy,
            modifier = Modifier.fillMaxWidth().height(54.dp),
        ) {
            if (state.busy && !manual) CircularProgressIndicator(Modifier.size(22.dp), strokeWidth = 2.dp,
                color = MaterialTheme.colorScheme.onPrimary)
            else Text(stringResource(R.string.scan_qr), maxLines = 1)
        }
        OutlinedButton(
            onClick = { manual = !manual },
            modifier = Modifier.fillMaxWidth().height(50.dp),
        ) { Text(stringResource(R.string.enter_manually), maxLines = 1) }

        if (manual) {
            OutlinedTextField(
                value = url, onValueChange = { url = it.trim() },
                label = { Text(stringResource(R.string.server_url)) },
                // Example only: the field starts empty, so nothing is sent
                // to a host the user did not choose.
                placeholder = { Text("https://hestia.example.org") },
                singleLine = true,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri, autoCorrectEnabled = false),
                modifier = Modifier.fillMaxWidth(),
            )
            OutlinedTextField(
                value = code, onValueChange = { code = it.uppercase().take(30) },
                label = { Text(stringResource(R.string.pairing_code)) },
                placeholder = { Text("XXXXX-XXXXX-XXXXX-XXXXX") },
                singleLine = true,
                keyboardOptions = KeyboardOptions(autoCorrectEnabled = false, capitalization = KeyboardCapitalization.Characters),
                modifier = Modifier.fillMaxWidth(),
            )
            Button(
                onClick = { scope.launch { state.pair(url, code, name) } },
                enabled = !state.busy && code.replace("-", "").trim().length >= 20 && url.startsWith("https://"),
                modifier = Modifier.fillMaxWidth().height(54.dp),
            ) {
                if (state.busy) CircularProgressIndicator(Modifier.size(22.dp), strokeWidth = 2.dp,
                    color = MaterialTheme.colorScheme.onPrimary)
                else Text(stringResource(R.string.pair_button), maxLines = 1)
            }
        }
        Spacer(Modifier.height(8.dp))
        Row(verticalAlignment = Alignment.CenterVertically) {
            Icon(painterResource(R.drawable.ic_lock), null, tint = Color(0xFF2F7D4F), modifier = Modifier.size(16.dp))
            Text(
                "  " + stringResource(R.string.secure_connection) + " · " + stringResource(R.string.pair_hint),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

@Composable
fun ChangePasswordScreen(state: AppState, forced: Boolean) {
    val scope = rememberCoroutineScope()
    var cur by remember { mutableStateOf("") }
    var new1 by remember { mutableStateOf("") }
    var new2 by remember { mutableStateOf("") }
    val mismatch = new2.isNotEmpty() && new1 != new2

    Scaffold(
        topBar = {
            TopAppBar(
                title = { Text(stringResource(if (forced) R.string.must_change_title else R.string.change_password)) },
                navigationIcon = {
                    if (!forced) IconBtn(R.drawable.ic_back, stringResource(R.string.back), { state.back() })
                },
                actions = {
                    if (forced) IconBtn(R.drawable.ic_logout, stringResource(R.string.sign_out),
                        { scope.launch { state.logout() } })
                },
            )
        },
    ) { pad ->
        Column(
            Modifier.padding(pad).imePadding().verticalScroll(rememberScrollState()).padding(20.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            if (forced) Text(stringResource(R.string.must_change_text), color = MaterialTheme.colorScheme.onSurfaceVariant)
            PasswordField(cur, { cur = it }, stringResource(R.string.current_password), Modifier.fillMaxWidth())
            PasswordField(new1, { new1 = it }, stringResource(R.string.new_password), Modifier.fillMaxWidth(),
                placeholder = stringResource(R.string.password_rules))
            PasswordField(new2, { new2 = it }, stringResource(R.string.repeat_password), Modifier.fillMaxWidth())
            if (mismatch) Text(stringResource(R.string.passwords_mismatch), color = MaterialTheme.colorScheme.error)
            Button(
                onClick = {
                    scope.launch {
                        if (state.changePassword(cur, new1)) {
                            cur = ""; new1 = ""; new2 = ""
                        }
                    }
                },
                enabled = !state.busy && cur.isNotEmpty() && new1.length >= 10 && new1 == new2,
                modifier = Modifier.fillMaxWidth().height(52.dp),
            ) { Text(stringResource(R.string.save)) }
        }
    }
}
