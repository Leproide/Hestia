/*
 * Hestia - shared lists for small groups (invite page for the Android app)
 * Copyright (C) 2026 Leproide
 * Author: https://github.com/Leproide
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * SPDX-License-Identifier: GPL-3.0-or-later
 */
// The pairing code arrives in the URL fragment (#v=1&c=CODE): browsers never
// send it to the server, so it does not end up in logs or Referer headers.
// This page only opens the app; the app shows the code and the user confirms.
(function () {
  'use strict';
  const APK = 'https://github.com/Leproide/Hestia/releases/latest';
  const PKG = 'io.github.leproide.hestia';
  const it = (navigator.language || '').toLowerCase().startsWith('it');
  const T = it ? {
    title: "Associa l'app Hestia",
    text: "Apri questa pagina sul telefono con l'app Hestia installata e tocca il pulsante: l'app si apre con server e codice già compilati, devi solo confermare.",
    open: "Apri nell'app",
    get: "Non hai ancora l'app? Scaricala da GitHub",
    manual: 'Oppure, nell\'app, scegli "Inserisci server e codice a mano":',
    server: 'Server', code: 'Codice',
    once: 'Il codice vale una sola volta. Non inoltrare questo link: chi lo usa per primo accede con l\'account a cui è destinato.',
    bad: 'Link non valido o incompleto. Chiedi un nuovo invito.',
    nohttps: 'Questa pagina deve essere aperta in https.',
  } : {
    title: 'Pair the Hestia app',
    text: 'Open this page on the phone with the Hestia app installed and tap the button: the app opens with server and code filled in, you only confirm.',
    open: 'Open in the app',
    get: "Don't have the app yet? Download it from GitHub",
    manual: 'Or, in the app, choose "Enter server and code manually":',
    server: 'Server', code: 'Code',
    once: 'The code works once. Do not forward this link: whoever uses it first signs in with the account it was made for.',
    bad: 'Invalid or incomplete link. Ask for a new invite.',
    nohttps: 'This page must be opened over https.',
  };
  document.documentElement.lang = it ? 'it' : 'en';
  // Same theme rule as the web UI default: follow the device.
  try {
    const t = localStorage.getItem('hestia.theme');
    const dark = t === 'dark' || (t !== 'light' && window.matchMedia('(prefers-color-scheme: dark)').matches);
    document.documentElement.dataset.theme = dark ? 'dark' : 'light';
  } catch { document.documentElement.dataset.theme = 'light'; }

  function el(tag, attrs, ...kids) {
    const e = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs || {})) {
      if (k === 'text') e.textContent = v; else e.setAttribute(k, v);
    }
    for (const c of kids) if (c) e.append(c);
    return e;
  }

  const root = document.getElementById('invite');
  const logo = el('img', { class: 'logo-img', src: '/assets/icon-192.png', alt: 'Hestia', width: '72', height: '72' });
  const q = new URLSearchParams(location.hash.slice(1));
  const code = (q.get('c') || '').toUpperCase();
  const server = location.origin;
  if (location.protocol !== 'https:') {
    root.append(logo, el('h1', { text: T.title }), el('p', { class: 'muted', text: T.nohttps }));
    return;
  }
  if (q.get('v') !== '1' || !/^[A-HJ-NP-Z2-9]{5}(-[A-HJ-NP-Z2-9]{5}){3}$/.test(code)) {
    root.append(logo, el('h1', { text: T.title }), el('p', { class: 'muted', text: T.bad }));
    return;
  }
  const params = 'v=1&s=' + encodeURIComponent(server) + '&c=' + encodeURIComponent(code);
  // Android browsers: intent:// opens the app or, without it, the download page.
  const android = /Android/i.test(navigator.userAgent);
  const href = android
    ? 'intent://pair?' + params + '#Intent;scheme=hestia;package=' + PKG +
      ';S.browser_fallback_url=' + encodeURIComponent(APK) + ';end'
    : 'hestia://pair?' + params;
  const box = el('div', { class: 'stack invite' });
  root.append(box);
  box.append(
    logo,
    el('div', { class: 'stack' }, el('h1', { text: T.title }), el('p', { class: 'muted', text: T.text })),
    el('a', { class: 'btn', href, text: T.open }),
    el('a', { class: 'btn secondary', href: APK, rel: 'noopener noreferrer', text: T.get }),
    el('p', { class: 'muted small', text: T.manual }),
    el('div', { class: 'kv' },
      el('span', { class: 'muted', text: T.server }), el('span', { class: 'mono', text: server }),
      el('span', { class: 'muted', text: T.code }), el('span', { class: 'mono', text: code })),
    el('p', { class: 'muted small', text: T.once }),
  );
})();
